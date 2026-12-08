## any-sdd

Spec-driven development service, CLI and MCP server in a single binary

### Options

```
      --config string         path to a config file layered over the discovered ones (default: $ANY_SDD_CONFIG)
      --database-url string   database URL
  -h, --help                  help for any-sdd
      --log-format string     log format: text or json
      --log-level string      log level: debug, info, warn, error
  -o, --output string         output format: text or json (default "text")
      --tenant string         local tenant (ANY_SDD_TENANT wins over this flag)
```

### SEE ALSO

* [any-sdd config](any-sdd_config.md)	 - Inspect the effective configuration
* [any-sdd migrate](any-sdd_migrate.md)	 - Apply pending database migrations to the local database and exit
* [any-sdd version](any-sdd_version.md)	 - Print build information

