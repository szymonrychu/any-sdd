## any-sdd admin import-origin

Add specs from another system, keeping their dates, authors and ids

### Synopsis

Add specs with their documents, tasks, comments and decisions to the tenant of
--tenant (else tenancy.default_tenant), keeping created_at, updated_at, the
author name (shown as "imported:<author>") and external_ref. The input is one
JSON object per spec (see docs/guides/import.md). Each spec is one
transaction. An item whose external_ref is already in the tenant is skipped and
left as it is, so a rerun adds only what is missing. Admin only; the server may
keep running on Postgres.

```
any-sdd admin import-origin <file.ndjson | -> [flags]
```

### Options

```
      --allow-undeclared-tenant   import into a --tenant that tenancy.tenants does not list (a tenant of the feed)
  -h, --help                      help for import-origin
```

### Options inherited from parent commands

```
      --config string         path to a config file layered over the discovered ones (default: $ANY_SDD_CONFIG)
      --database-url string   database URL
      --log-format string     log format: text or json
      --log-level string      log level: debug, info, warn, error
  -o, --output string         output format: text or json (default "text")
      --tenant string         local tenant (ANY_SDD_TENANT wins over this flag)
```

### SEE ALSO

* [any-sdd admin](any-sdd_admin.md)	 - Administer the local database (backup export and import, origin import)

