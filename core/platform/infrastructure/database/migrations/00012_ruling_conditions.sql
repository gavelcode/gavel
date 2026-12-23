-- +goose Up

ALTER TABLE rulings ADD COLUMN conditions JSONB;
