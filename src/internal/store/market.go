package store

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// CreateMarket writes the market item and its N bucket state items, all `open`. Idempotent.
func (s *Store) CreateMarket(ctx context.Context, market string, buckets int) error {
	items := []map[string]types.AttributeValue{{"pk": str(marketPK(market)), "sk": str("STATE"), "buckets": num(int64(buckets)),
		"applied_result_version": num(0), "closed_v": num(0)}}
	for b := 0; b < buckets; b++ {
		items = append(items, map[string]types.AttributeValue{"pk": str(bucketPK(market, b)), "sk": str("STATE"), "state": str("open")})
	}
	for _, it := range items {
		_, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(s.Betting), Item: it, ConditionExpression: aws.String("attribute_not_exists(pk)")})
		if err != nil && !isConditionFailed(err) {
			return err
		}
	}
	return nil
}

// Market is the market item.
type Market struct {
	Buckets              int
	AppliedResultVersion int64
	ClosedV              int64 // close barrier: every bucket is verified closed for this version
}

// GetMarket reads the market item strongly.
func (s *Store) GetMarket(ctx context.Context, market string) (Market, error) {
	out, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.Betting), Key: key(marketPK(market), "STATE"), ConsistentRead: aws.Bool(true)})
	if err != nil {
		return Market{}, err
	}
	if out.Item == nil {
		return Market{}, ErrNotFound
	}
	return Market{Buckets: int(getN(out.Item, "buckets")), AppliedResultVersion: getN(out.Item, "applied_result_version"), ClosedV: getN(out.Item, "closed_v")}, nil
}

// ApplyResultVersion stores version v if it is newer. It returns ErrAlreadyApplied for the same version
// (the caller resumes) and ErrStale for an older one.
func (s *Store) ApplyResultVersion(ctx context.Context, market string, v int64) error {
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: aws.String(s.Betting), Key: key(marketPK(market), "STATE"),
		UpdateExpression:          aws.String("SET applied_result_version = :v"),
		ConditionExpression:       aws.String("attribute_exists(pk) AND applied_result_version < :v"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":v": num(v)}})
	if !isConditionFailed(err) {
		return err
	}
	m, gerr := s.GetMarket(ctx, market)
	switch {
	case gerr != nil:
		return gerr
	case m.AppliedResultVersion == v:
		return ErrAlreadyApplied
	default:
		return ErrStale
	}
}

// CloseBucket closes one bucket and records the first version that closed it. Idempotent.
func (s *Store) CloseBucket(ctx context.Context, market string, bucket int, v int64) error {
	err := retryTxnConflict(ctx, func() error {
		_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: aws.String(s.Betting), Key: key(bucketPK(market, bucket), "STATE"),
			UpdateExpression:          aws.String("SET #state = :closed, closed_v = if_not_exists(closed_v, :v)"),
			ConditionExpression:       aws.String("attribute_exists(pk)"),
			ExpressionAttributeNames:  map[string]string{"#state": "state"},
			ExpressionAttributeValues: map[string]types.AttributeValue{":closed": str("closed"), ":v": num(v)}})
		return err
	})
	if isConditionFailed(err) {
		return fmt.Errorf("bucket %d of %s: %w", bucket, market, ErrNotFound)
	}
	return err
}

// SetCloseBarrier verifies, with strong reads, that every bucket is closed, then records the barrier.
func (s *Store) SetCloseBarrier(ctx context.Context, market string, v int64) error {
	m, err := s.GetMarket(ctx, market)
	if err != nil {
		return err
	}
	for b := 0; b < m.Buckets; b++ {
		out, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.Betting), Key: key(bucketPK(market, b), "STATE"), ConsistentRead: aws.Bool(true)})
		if err != nil {
			return err
		}
		if getS(out.Item, "state") != "closed" {
			return fmt.Errorf("bucket %d still open: %w", b, ErrBarrier)
		}
	}
	_, err = s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: aws.String(s.Betting), Key: key(marketPK(market), "STATE"),
		UpdateExpression: aws.String("SET closed_v = :v"), ConditionExpression: aws.String("closed_v < :v"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":v": num(v)}})
	if isConditionFailed(err) {
		return nil // already set for v or a later version
	}
	return err
}
