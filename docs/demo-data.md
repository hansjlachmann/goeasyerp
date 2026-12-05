# Demo data

Routine 901 "Create Demo Data" fills a company with demo data: countries
(NO, DK, GB), payment terms, and Norwegian, Danish and English customers with a
year of customer ledger entries. The data is in `backend/business-logic/demodata/data/*.yaml`.

1. Create a company, e.g. `demo01` with display name "Demo Company 01", and switch to it (Ctrl+O).
2. Add a Job Queue line: Object ID to Run `901`, Parameter `SMALL`, `LARGE` or `HEAVY`.
3. Run it (F9), or set it to Ready with a Next Start to let the scheduler run it.

| Size  | Customers | Ledger entries | Use |
|-------|-----------|----------------|-----|
| SMALL | 20        | ~540           | demos, screenshots, E2E |
| LARGE | 10,000    | ~140,000       | paging, search and performance tests |
| HEAVY | 200       | ~190,000 (~1,000 per customer, 2 years) | volume tests for calculated totals |

The run is one transaction (all or nothing), produces the same data every time
(fixed random seed, dates relative to the run date), and marks the company as a
demo company (Companies: Demo Company). Run again in a demo company, it first deletes
all of the company's data except the job queue and user setup, and creates the demo
again — only for a user with the role SUPER, run from the page (F9), after a question;
a scheduled run never does. A company with customers that is not a demo company is
refused: demo data never deletes real data.
Every run is logged in Job Queue Entries.
