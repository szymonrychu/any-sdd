package config

import (
	"net/url"
	"path/filepath"
)

// DatabaseFor is the store of one local tenant: with sqlite and a tenant, its own
// file <data_dir>/tenants/<tenant>.db (the store creates the directory);
// otherwise the configured database, which postgres shares across tenants.
func (c Config) DatabaseFor(tenant string) Database {
	if tenant == "" || c.Database.Driver != "sqlite" {
		return c.Database
	}
	return Database{Driver: "sqlite", URL: sqliteURL(filepath.Join(c.DataDir, "tenants", tenant+".db"))}
}

// sqliteURL is the file: URL of the SQLite file at path, percent-escaped so a
// path holding %, ? or # names that file.
func sqliteURL(path string) string {
	return "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
}
