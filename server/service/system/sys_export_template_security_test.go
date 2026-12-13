package system

import "testing"

func TestValidateReadOnlySQL(t *testing.T) {
	tests := []struct {
		name    string
		sql     string
		wantErr bool
	}{
		{name: "select", sql: "SELECT id, name FROM sys_users WHERE id = @id"},
		{name: "with", sql: "WITH users AS (SELECT id FROM sys_users) SELECT id FROM users"},
		{name: "select function", sql: "SELECT REPLACE(name, 'a', 'b') FROM sys_users"},
		{name: "update", sql: "UPDATE sys_users SET name = @name", wantErr: true},
		{name: "multi statement", sql: "SELECT id FROM sys_users; DROP TABLE sys_users", wantErr: true},
		{name: "comment", sql: "SELECT id FROM sys_users -- comment", wantErr: true},
		{name: "destructive cte", sql: "WITH deleted AS (DELETE FROM sys_users RETURNING id) SELECT id FROM deleted", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateReadOnlySQL(tt.sql)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateReadOnlySQL() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateImportSQL(t *testing.T) {
	tests := []struct {
		name    string
		sql     string
		wantErr bool
	}{
		{name: "insert", sql: "INSERT INTO sys_users(name) VALUES(@name)"},
		{name: "update", sql: "UPDATE sys_users SET name = @name WHERE id = @id"},
		{name: "select", sql: "SELECT id FROM sys_users", wantErr: true},
		{name: "delete", sql: "DELETE FROM sys_users WHERE id = @id", wantErr: true},
		{name: "multi statement", sql: "INSERT INTO sys_users(name) VALUES(@name); DROP TABLE sys_users", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateImportSQL(tt.sql)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateImportSQL() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
