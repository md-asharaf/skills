---
title: A Schema for Each Module, Published Views, and Foreign Keys
impact: HIGH
sections: "§3.7"
enforced_by: a project check of table owners and readers (GATES.md) + database test + review
---

## Tables of a Module (§3.7)
For an app with module borders (`arch-module-borders` §3.6). Example and sources: [../references/module-setup.md](../references/module-setup.md).

- **One schema for each module**, named like the module, in one database with one journal of migrations. The shared layer has its own for audit, event, job and idempotency rows. The table definitions of a module stand in one folder of its name. SQL names the schema (`orders.order_lines`) and never relies on `search_path`. Where one database has no schemas (MySQL, SQLite), the module's name is the prefix of its tables.
- **Only the owner** writes, locks and reads its tables. Others have two ways:
  1. **Ask the owner's service**, with a list of ids, when the answer follows a rule or decides about a change.
  2. **Read a published view**, which its name shows (such as `published_<table>`), when a query joins, filters, sorts or counts by its rows. A plain stored value that the view already shows may come from there too, instead of a method that only passes it on.
- **A published view** stands in the owner's schema, names its columns one by one and leaves out secrets. It has at most a `WHERE`, so that the indexes of the table stay in use, and reads no other view and no table of another module. Only higher modules on the list read it.
- **Read-only for real:** PostgreSQL lets people write through such a simple view. Take `INSERT`, `UPDATE` and `DELETE` on it away from the app's login, also when that login owns the view; without `UPDATE` no row can be locked through the view either. With row level security add `security_invoker = true`.
- **It is a contract:** add columns at its end, and remove one only after its last reader. The database refuses to drop a column that a view uses; never answer that with `CASCADE`.
- **Foreign keys** may point to a lower module, never to a higher one.
- **The check refuses:** a table or view outside the folder and schema of its owner; a write, lock or read of a table of another module, also as text in SQL or through `import *`; a reader that is not on the list. Each refusal is shown on a bad example.
- A project that decides otherwise records why.
