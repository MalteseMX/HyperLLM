// Package migrations embeds PostgreSQL goose SQL migration files
// (00001_*.sql with -- +goose Up / -- +goose Down) and serves as the
// single schema source for sqlc.
package migrations
