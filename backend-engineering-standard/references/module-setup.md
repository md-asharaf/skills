# Module Setup of a Server App (`arch-module-entry.md`, `arch-module-borders.md`, `arch-module-tables.md`)

## Example

```text
src/
  api.ts  worker.ts          start code: connects the parts of each program
  modules/
    customers/               lowest: calls nobody
      index.ts               the only file others may import
      customers.{module,service,repository}.ts
    orders/                  may call customers
    reports/                 may call orders and customers
  shared/                    what all modules agree on: events, audit entries
  infrastructure/            database, queue, mail with their ports
    database/customers/      tables and views of the schema "customers"
  helpers/                   small tools without a business word
module-map.json
```

The names are an example; the roles behind them are the rule (`arch-three-rings.md` §2.2).

```json
{
  "order": ["customers", "orders", "reports"],
  "viewReaders": { "published_customers": ["orders", "reports"] },
  "exceptions": {}
}
```

```typescript
export { CustomersModule } from './customers.module';
export { CustomersService } from './customers.service';
export type { Customer } from './customers.interface';
```

The owner publishes only what others may see (`email` stays private), and the app cannot write through the view:
```sql
CREATE SCHEMA customers;
CREATE VIEW customers.published_customers AS
  SELECT id, project_id, name, deleted_at FROM customers.customers;
REVOKE INSERT, UPDATE, DELETE ON customers.published_customers FROM app_login;
```

A list of `orders` joins the view and leaves out deleted customers; whether a customer may order is a rule, so `orders` asks `CustomersService` for it:
```sql
SELECT o.id, o.total, c.name AS customer_name
  FROM orders.orders o
  JOIN customers.published_customers c ON c.id = o.customer_id AND c.project_id = o.project_id
 WHERE o.project_id = $1 AND c.deleted_at IS NULL AND o.id < $2
 ORDER BY o.id DESC
 LIMIT $3;
```

## Moving an Existing App

1. Name the modules, their order and the owner of each table, and count today's violations.
2. Add the checks with these violations on a list that may only shrink. From here on no new one gets in.
3. Give each module its entry point, then its schema, one module at a time and without changing behaviour.
4. Replace the reads, writes and locks on the list, until it is empty or each rest has a recorded reason.

`ALTER TABLE ... SET SCHEMA` keeps rows, indexes, constraints and owned sequences, but it locks the table, and the version of the app that is still running looks for the former name. When the app is live, plan a short stop, or leave a simple view under the former name until that version is gone: reads, writes and row locks go through it. With the approval of the owner it is the one entry added to the list later, and it leaves the list when it is dropped.

Measure the large lists before and after. A simple view costs nothing in the plan, but a query that now asks a service first may need one more statement.

## Why This Setup

| Part | Proven in | Against it |
| :--- | :--- | :--- |
| One app first | [Martin Fowler](https://martinfowler.com/bliki/MonolithFirst.html), [Shopify](https://shopify.engineering/deconstructing-monolith-designing-software-maximizes-developer-productivity) | A part with its own load or language may need its own service |
| One entry point for each module | the [lint rule of Nx](https://github.com/nrwl/nx/blob/master/packages/eslint-plugin/src/rules/enforce-module-boundaries.ts), [Feature-Sliced Design](https://feature-sliced.design/docs/reference/public-api), [Backstage](https://backstage.io/docs/architecture-decisions/adrs-adr004), which also uses index files inside a package | [NestJS](https://docs.nestjs.com/fundamentals/circular-dependency) advises against barrel files for module and provider classes, because of cycles |
| Borders that a tool checks | [Spring Modulith](https://docs.spring.io/spring-modulith/reference/verification.html), [GitLab](https://docs.gitlab.com/development/database/multiple_databases/) | |
| Only the owner writes | [Fleet](https://github.com/fleetdm/fleet/blob/main/docs/Contributing/architecture/modular-monolith/README.md), [Medusa](https://docs.medusajs.com/learn/fundamentals/modules/isolation) | |
| A schema for each module | [Supabase](https://supabase.com/docs/guides/database/postgres/roles) (`auth`, `storage` and `realtime` in one database), a [reference project](https://github.com/kgrzybek/modular-monolith-with-ddd), [Milan Jovanović](https://milanjovanovic.tech/blog/how-to-keep-your-data-boundaries-intact-in-a-modular-monolith) | GitLab names the owner only in code, because moving its live tables was too complex; Fleet uses prefixes |
| Views for lists and reports | Milan Jovanović | Fleet joins the tables directly and says that this couples the modules; Medusa joins outside the database. Views must be replaced when a module moves to a database of its own |
| Foreign keys to a lower module | [Milan Jovanović](https://milanjovanovic.tech/blog/modular-monolith-data-isolation) keeps them in one database | [Medusa](https://docs.medusajs.com/learn/fundamentals/module-links) sets none between modules |
| Each module handles its part of a deletion | [Moodle](https://moodledev.io/docs/4.5/apis/subsystems/privacy), where every plugin says what it stores, or that it stores nothing | |
| Shared layer and helpers apart | [shared kernel](https://milanjovanovic.tech/blog/shared-kernel-pattern-modular-monolith), [go-kit](https://pkg.go.dev/github.com/go-kit/kit@v0.13.0/util) | |
