#!/usr/bin/env python3
"""Render every page-limited deliverable to A4 PDF with headless Chrome and report its pages.

Format: A4, 20 mm margins, GitHub's body (16 px), tables (16 px, 6/13 px padding) and inline code (85%), Mermaid 11 rendered, diagrams kept whole.
Needs Google Chrome and network access to jsdelivr (marked, mermaid).
Usage: python3 scripts/page_check.py [--allow-missing]   (a missing deliverable fails unless allowed)
"""
import json, pathlib, re, subprocess, sys, tempfile

LIMITS = {"README.md": 1, "docs/assumptions.md": 1, "docs/architecture.md": 6, "docs/data-and-events.md": 5,
          "docs/operations.md": 3, "ai/notes.md": 1}
LIMITS.update({str(p): 1 for p in sorted(pathlib.Path("docs/decisions").glob("0*.md"))})
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
HTML = """<!doctype html><html><head><meta charset="utf-8"><style>@page{size:A4;margin:20mm}
body{margin:0;font:16px/1.5 -apple-system,Segoe UI,Helvetica,Arial,sans-serif;color:#1f2328}code{font-size:85%}table{border-collapse:collapse;font-size:16px}
td,th{border:1px solid #d0d7de;padding:6px 13px}pre{background:#f6f8fa;padding:12px;font-size:13px;white-space:pre-wrap}
.mmd{break-inside:avoid;text-align:center}.mmd svg{max-width:100%;height:auto}</style>
<script src="https://cdn.jsdelivr.net/npm/marked@12/marked.min.js"></script><script type="module">
import mermaid from "https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs";
const md = __MD__; const codes = []; const r = new marked.Renderer();
r.code = (c, l) => { if (l === "mermaid") { codes.push(c); return `<div class="mmd" id="m${codes.length-1}"></div>`; }
  return `<pre><code>${c.replace(/</g,"&lt;")}</code></pre>`; };
document.getElementById("c").innerHTML = marked.parse(md, {renderer: r}); mermaid.initialize({startOnLoad:false});
for (let i = 0; i < codes.length; i++) { const {svg} = await mermaid.render("s" + i, codes[i]); document.getElementById("m" + i).innerHTML = svg; }
</script></head><body><div id="c"></div></body></html>"""

ok = True
with tempfile.TemporaryDirectory() as tmp:
    for doc, limit in LIMITS.items():
        src = pathlib.Path(doc)
        if not src.exists():
            print(f"{doc:55} missing"); ok &= "--allow-missing" in sys.argv; continue
        html, pdf = pathlib.Path(tmp, "p.html"), pathlib.Path(tmp, "p.pdf")
        html.write_text(HTML.replace("__MD__", json.dumps(src.read_text())))
        subprocess.run([CHROME, "--headless=new", "--disable-gpu", f"--user-data-dir={tmp}/profile",
                        "--virtual-time-budget=20000", "--no-pdf-header-footer", f"--print-to-pdf={pdf}",
                        f"file://{html}"], capture_output=True)
        pages = len(re.findall(rb"/Type\s*/Page[^s]", pdf.read_bytes()))
        flag = "OK" if pages <= limit else "OVER"
        ok &= pages <= limit
        print(f"{doc:55} {pages} / {limit}  {flag}")
sys.exit(0 if ok else 1)
