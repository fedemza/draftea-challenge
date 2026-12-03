// Package store is the DynamoDB adapter of the slice: four tables, the conditional transactions that turn
// domain decisions into writes, and an invariant checker used by the tests.
package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Typed storage outcomes. The app layer decides what each one means for the caller.
var (
	ErrWalletChanged  = errors.New("wallet condition failed")
	ErrBucketClosed   = errors.New("bucket closed")
	ErrKeyExists      = errors.New("idempotency key already has an outcome")
	ErrConflict       = errors.New("transaction conflict")
	ErrAlreadyApplied = errors.New("already applied")
	ErrNotFound       = errors.New("not found")
	ErrBarrier        = errors.New("market close barrier not set for this version")
	ErrStale          = errors.New("result version is older than the applied one")
)

// Store wraps a DynamoDB client and the four table names of docs/data-and-events.md.
type Store struct {
	db                               *dynamodb.Client
	Ledger, Betting, Events, Control string
}

// Config selects the endpoint. An empty Endpoint means real AWS with the default credential chain.
type Config struct {
	Endpoint string // e.g. http://localhost:8000 for DynamoDB Local
	Region   string
	Prefix   string // table name prefix, unique per test run
}

// New builds a Store. With an Endpoint it uses static dummy credentials, as DynamoDB Local requires.
func New(ctx context.Context, c Config) (*Store, error) {
	opts := []func(*config.LoadOptions) error{config.WithRegion(c.Region)}
	if c.Endpoint != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("local", "local", "")))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	db := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
		}
	})
	p := c.Prefix
	return &Store{db: db, Ledger: p + "-ledger", Betting: p + "-betting", Events: p + "-events", Control: p + "-control"}, nil
}

// CreateTables creates the four on-demand tables (pk, sk strings) and waits until they are active.
func (s *Store) CreateTables(ctx context.Context) error {
	for _, name := range []string{s.Ledger, s.Betting, s.Events, s.Control} {
		_, err := s.db.CreateTable(ctx, &dynamodb.CreateTableInput{
			TableName:   aws.String(name),
			BillingMode: types.BillingModePayPerRequest,
			AttributeDefinitions: []types.AttributeDefinition{
				{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
				{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
			},
			KeySchema: []types.KeySchemaElement{
				{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
				{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
			},
		})
		if err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
		w := dynamodb.NewTableExistsWaiter(s.db)
		if err := w.Wait(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(name)}, 2*60e9); err != nil {
			return err
		}
	}
	return nil
}

// DeleteTables removes the four tables (test cleanup).
func (s *Store) DeleteTables(ctx context.Context) {
	for _, name := range []string{s.Ledger, s.Betting, s.Events, s.Control} {
		_, _ = s.db.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(name)})
	}
}

// ---- keys (docs/data-and-events.md §2) ---------------------------------------------------------------

func seqKey(prefix string, n int64) string { return fmt.Sprintf("%s#%020d", prefix, n) }
func walletPK(user, cur string) string     { return "W#" + user + "#" + cur }
func bucketPK(market string, b int) string { return "B#" + market + "#" + strconv.Itoa(b) }
func marketPK(market string) string        { return "M#" + market }
func idemPK(user, key string) string       { return "I#" + user + "#" + key }
func key(pk, sk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"pk": str(pk), "sk": str(sk)}
}

// ---- attribute helpers ------------------------------------------------------------------------------

func str(v string) types.AttributeValue { return &types.AttributeValueMemberS{Value: v} }
func num(v int64) types.AttributeValue {
	return &types.AttributeValueMemberN{Value: strconv.FormatInt(v, 10)}
}
func getS(m map[string]types.AttributeValue, k string) string {
	if v, ok := m[k].(*types.AttributeValueMemberS); ok {
		return v.Value
	}
	return ""
}
func getN(m map[string]types.AttributeValue, k string) int64 {
	if v, ok := m[k].(*types.AttributeValueMemberN); ok {
		n, _ := strconv.ParseInt(v.Value, 10, 64)
		return n
	}
	return 0
}

// cancellation returns the per-item reason codes of a cancelled transaction, or nil.
func cancellation(err error) []string {
	var tce *types.TransactionCanceledException
	if !errors.As(err, &tce) {
		return nil
	}
	codes := make([]string, len(tce.CancellationReasons))
	for i, r := range tce.CancellationReasons {
		codes[i] = aws.ToString(r.Code)
	}
	return codes
}

func anyCode(codes []string, code string) bool {
	for _, c := range codes {
		if c == code {
			return true
		}
	}
	return false
}

// retryTxnConflict runs a single-item write, retrying while a transaction in flight holds the item: DynamoDB
// rejects the write with TransactionConflictException, which the SDK does not retry. The bucket item is
// checked by every placement and the wallet is in every money transaction, so their plain writes need this.
func retryTxnConflict(ctx context.Context, write func() error) error {
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		var tce *types.TransactionConflictException
		if err = write(); !errors.As(err, &tce) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 5 * time.Millisecond):
		}
	}
	return fmt.Errorf("%w: %v", ErrConflict, err)
}

func isConditionFailed(err error) bool {
	var ccf *types.ConditionalCheckFailedException
	return errors.As(err, &ccf)
}
