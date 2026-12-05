# The GoEasyERP API

Outside programs read and write GoEasyERP's data through the **table API**: every table has the
same addresses to list, read, insert, modify and delete its records. The same business rules
apply as on the pages: field checks, the tables' triggers, number series, permissions.

## Getting access

An integration calls the API with an **API token** of an integration user. A token belongs to one
user and one company, and can do what that user's roles allow there, nothing more. How to set
one up (role, permissions, user, token): [Integration users and API tokens](operations.md#integration-users-and-api-tokens).

Send the token in every request:

```
Authorization: Bearer gee_<token id>_<secret>
```

## The API description (OpenAPI)

`GET /api/openapi.json` gives an [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) description
of the table API **as the caller may use it**:

- only the tables the caller may read, with insert, modify and delete only where the caller's
  roles allow them;
- a schema per table from its definition: the fields with their types, lengths, options,
  whether they are part of the primary key, required, or read only (calculated fields and
  fields the system sets), and the field captions as titles. Secret fields (password hashes) are
  left out;
- the version of the server that answers it, with its installed apps.

Load it into a tool that reads OpenAPI (Postman, Insomnia, an n8n HTTP node, a client generator)
to see the addresses and fields. The whole description is large (a few MB for a user who may
read every table). Ask for the tables you need with `tables`:

```bash
curl -H "Authorization: Bearer gee_…" \
  "https://erp.example.com/api/openapi.json?tables=Vendor,Purchase_Header,Purchase_Line" \
  -o goeasyerp-openapi.json
```

A table named in `tables` that does not exist, or that the caller may not read, answers 404.
**API Endpoints** (Administration) lists the same addresses on a page.

## Addresses

| Method | Address | Permission | What it does |
| --- | --- | --- | --- |
| GET | `/api/tables/<table>/list` | read | The records in the filters |
| GET | `/api/tables/<table>/card/<key>` | read | One record, with its calculated fields |
| POST | `/api/tables/<table>/insert` | insert | Insert a record |
| PUT | `/api/tables/<table>/modify/<key>` | modify | Change a record's fields |
| DELETE | `/api/tables/<table>/delete/<key>` | delete | Delete a record |

- `<table>` is the table's API name (`Vendor`, `Purchase_Header`, `G_L_Account`), as in the
  description and on API Endpoints.
- `<key>` is the record's primary key. A key of several fields is its values joined by commas,
  in key order: a purchase order line is `1,PO000012,10000` (document type, document no., line
  no.). URL-encode the key.
- A setup table (General Ledger Setup, Sales & Receivables Setup …) has one record and no key:
  `/card` and `/modify`.
- Ledger entries and registers are written by posting only: they have no insert or delete, and
  modify changes only the few fields users may change on them (a customer entry's Due Date, On
  Hold …).

## Values

| Field type | In JSON | Example |
| --- | --- | --- |
| Code, Text | string | `"V00010"` — codes are stored in capitals |
| Decimal | string with a point | `"1234.50"` (insert and modify also take a number) |
| Integer | number | `10000` |
| Boolean | true / false | `true` |
| Option | its number | `1` (the description names each number) |
| Date | `YYYY-MM-DD`, blank `""` | `"2026-12-05"`; a closing date is `"C2026-12-31"` |
| DateTime | RFC 3339, blank `""` | `"2026-12-05T14:30:00Z"` |

Picture and file fields are `true` when there is one; they have their own addresses.

## Reading

`/list` takes these query parameters (JSON values URL-encoded, e.g. with `curl -G --data-urlencode`):

- `filters`: `[{"field": "no", "expression": "V00010..V00090"}]`. Expressions as in the filter
  pane: a value, `a..b`, `a..`, `..b`, `<`, `<=`, `>`, `>=`, `<>`, `|` (or), `*` (any text),
  `''` (blank). Dates as `YYYY-MM-DD`, Yes/No fields as `true`/`false`, options by number.
- `flow_filters`: filters of the calculated fields, e.g. a balance up to a date:
  `[{"field": "date_filter", "expression": "..2026-12-31"}]`.
- `search` and `search_fields`: text to find (contains, any case) in the fields listed.
- `sort_by` and `sort_order` (`asc`, `desc`).
- `offset` and `limit`, or `page` and `page_size`: at most 1,000 records a time; `data.total` is
  the number of all records in the filters. Without them at most 10,000 come back, and
  `data.truncated` says when more matched.
- `compact=true` with `fields=["no","name","balance_lcy"]`: only those fields (and the primary
  key), without the captions the pages need. Recommended for integrations.

```bash
curl -G -H "Authorization: Bearer gee_…" https://erp.example.com/api/tables/Vendor/list \
  --data-urlencode compact=true \
  --data-urlencode 'fields=["no","name","balance_lcy"]' \
  --data-urlencode 'filters=[{"field":"blocked","expression":"false"}]' \
  --data-urlencode limit=100
```

## Writing

Insert and modify take the record's fields as a JSON object. Each field sent is validated as if
it were typed on a page, in the table's field order, so a field's rules can fill others (a
vendor number fills the order's address, payment terms and currency). Then the record is saved
with its triggers, in one transaction. Modify needs only the fields to change; changing a
primary key field renames the record.

```bash
curl -X POST -H "Authorization: Bearer gee_…" -H "Content-Type: application/json" \
  https://erp.example.com/api/tables/Purchase_Header/insert \
  -d '{"document_type": 2, "buy_from_vendor_no": "V00010", "vendor_invoice_no": "INV-4711"}'
```

A blank number on a table with a number series (customers, vendors, items, documents …) takes
the next number of the series. The answer holds the saved record, with what the triggers filled.

## Answers

Every answer is JSON: `{"success": true, "data": …}` or `{"success": false, "error": "…"}`. The
message is in the user's language.

| Status | Meaning |
| --- | --- |
| 200 | Done |
| 400 | Refused: a field's value, a filter, or a rule of the table (the message says which) |
| 401 | No valid token: unknown, revoked or expired, or its user is not active |
| 403 | The user's roles do not allow it, or the table is a posted one |
| 404 | No such record or table |
| 409 | The record exists already; the token's company is not the one in `X-Company`; or a question (below) |
| 429 | Too many requests: 300 a minute per address; ten failed tokens from one address lock it for 15 minutes |

**Questions.** A rule that would ask the user a question (for example whether to change the lines
when an order's vendor changes) answers 409 with the question in the header `X-App-Question`
(URL-encoded text). Nothing is saved. Send the same request again with `X-App-Answers: 1` (Yes)
or `0` (No); several answers comma-separated, in the order the questions came.

**Notes.** A message the user would see as a note (a number series running out, a credit limit
warning) comes in the header `X-App-Notes` (a URL-encoded JSON list of texts) of a successful
answer.

## Not in the API description yet

Running routines and reports (posting, printing) goes through the job API the pages use, which
is not described yet. Document attachments have their own addresses, listed on API Endpoints.
