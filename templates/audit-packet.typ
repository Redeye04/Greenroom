// Greenroom Audit Packet — Typst Template
// Invoked optionally when `typst` is present on PATH; Greenroom also ships a
// built-in pure-Go PDF generator so single-binary deployments work anywhere.

#set page(paper: "a4", margin: 1.8cm)
#set text(font: "Inter", size: 10pt)

#let data = json("audit-data.json")

= #data.event_name — Financial Audit Packet
#text(fill: rgb("#555555"))[Generated #data.generated_at · Currency: #data.currency]

#line(length: 100%, stroke: 0.5pt + rgb("#cccccc"))

== Budget Summary
Total Allocated: *#data.total_budget* · Total Spent: *#data.total_spent*

#table(
  columns: (2fr, 1fr, 1fr),
  inset: 6pt,
  [*Bucket*], [*Allocated*], [*Spent*],
  ..data.buckets.map(b => (b.name, b.allocated, b.spent)).flatten()
)

== Itemized Ledger & Approval Trail
#table(
  columns: (1.2fr, 1.4fr, 0.9fr, 0.9fr, 1.2fr),
  inset: 5pt,
  [*Kind / Bucket*], [*Merchant & Memo*], [*Amount*], [*Status*], [*Payout Ref*],
  ..data.entries.map(e => (e.category, e.merchant + " — " + e.memo, e.amount, e.status, e.payment_ref)).flatten()
)
