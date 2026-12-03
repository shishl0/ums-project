-- Runs once, when the Docker volume is created: a separate database for `go test`.
CREATE DATABASE project_ums_test OWNER ums;
