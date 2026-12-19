## any-sdd spec move

Change a spec's priority: rank it before or after another spec

```
any-sdd spec move <spec> [flags]
```

### Options

```
      --after string    rank the spec directly after this spec
      --before string   rank the spec directly before this spec
  -h, --help            help for move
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

* [any-sdd spec](any-sdd_spec.md)	 - Create, list, show, update and reprioritise specs

