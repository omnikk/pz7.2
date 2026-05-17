package repository

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq" // Р Т‘РЎР‚Р В°Р в„–Р Р†Р ВµРЎР‚ РЎР‚Р ВµР С–Р С‘РЎРѓРЎвЂљРЎР‚Р С‘РЎР‚РЎС“Р ВµРЎвЂљРЎРѓРЎРЏ РЎвЂЎР ВµРЎР‚Р ВµР В· init()

	"github.com/omnikk/pz7/services/tasks/internal/service"
)

type PostgresRepo struct {
	db *sql.DB
}

// NewPostgres Р С•РЎвЂљР С”РЎР‚РЎвЂ№Р Р†Р В°Р ВµРЎвЂљ РЎРѓР С•Р ВµР Т‘Р С‘Р Р…Р ВµР Р…Р С‘Р Вµ Р С‘ Р С—РЎР‚Р С•Р Р†Р ВµРЎР‚РЎРЏР ВµРЎвЂљ Р ВµР С–Р С• Р С—Р С‘Р Р…Р С–Р С•Р С.
// Р СњР В° Р Р†РЎвЂ¦Р С•Р Т‘ РІР‚вЂќ Р С–Р С•РЎвЂљР С•Р Р†РЎвЂ№Р в„– DSN (РЎвЂћР С•РЎР‚Р СР В°РЎвЂљ РЎРѓР С. Р Р† main.go).
func NewPostgres(dsn string) (*PostgresRepo, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}

	// Р Т‘Р С• Р С—Р ВµРЎР‚Р Р†Р С•Р С–Р С• РЎР‚Р ВµР В°Р В»РЎРЉР Р…Р С•Р С–Р С• Р В·Р В°Р С—РЎР‚Р С•РЎРѓР В° РЎРѓР С•Р ВµР Т‘Р С‘Р Р…Р ВµР Р…Р С‘Р Вµ Р Р…Р Вµ Р С—РЎР‚Р С•Р Р†Р ВµРЎР‚РЎРЏР ВµРЎвЂљРЎРѓРЎРЏ РІР‚вЂќ Р С—Р С‘Р Р…Р С–РЎС“Р ВµР С РЎРѓР В°Р СР С‘
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetMaxOpenConns(10)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("db.Ping: %w", err)
	}
	return &PostgresRepo{db: db}, nil
}

func (r *PostgresRepo) Close() error {
	return r.db.Close()
}

// ----- CRUD -----

func (r *PostgresRepo) Create(t service.Task) (service.Task, error) {
	var dueDate any
	if t.DueDate == "" {
		dueDate = nil
	} else {
		dueDate = t.DueDate
	}

	const q = `
		INSERT INTO tasks (id, title, description, due_date, done)
		VALUES ($1, $2, $3, $4::date, $5)
		RETURNING id, title, description, COALESCE(due_date::text, ''), done`

	var out service.Task
	err := r.db.QueryRow(q, t.ID, t.Title, t.Description, dueDate, t.Done).
		Scan(&out.ID, &out.Title, &out.Description, &out.DueDate, &out.Done)
	if err != nil {
		return service.Task{}, fmt.Errorf("insert task: %w", err)
	}
	return out, nil
}

func (r *PostgresRepo) List() ([]service.Task, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks
		ORDER BY created_at`

	rows, err := r.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("select tasks: %w", err)
	}
	defer rows.Close()

	return scanTasks(rows)
}

func (r *PostgresRepo) Get(id string) (service.Task, bool, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks WHERE id = $1`

	var t service.Task
	err := r.db.QueryRow(q, id).
		Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done)
	if err == sql.ErrNoRows {
		return service.Task{}, false, nil
	}
	if err != nil {
		return service.Task{}, false, fmt.Errorf("get task: %w", err)
	}
	return t, true, nil
}

func (r *PostgresRepo) Update(id string, title *string, done *bool) (service.Task, bool, error) {
	// COALESCE($1, title) РІР‚вЂќ Р ВµРЎРѓР В»Р С‘ title == nil, Р С•РЎРѓРЎвЂљР В°Р Р†Р В»РЎРЏР ВµР С РЎРѓРЎвЂљР В°РЎР‚Р С•Р Вµ Р В·Р Р…Р В°РЎвЂЎР ВµР Р…Р С‘Р Вµ.
	// Р В­РЎвЂљР С• Р С—Р С•Р В·Р Р†Р С•Р В»РЎРЏР ВµРЎвЂљ Р С•Р В±Р Р…Р С•Р Р†Р В»РЎРЏРЎвЂљРЎРЉ Р Р†РЎвЂ№Р В±Р С•РЎР‚Р С•РЎвЂЎР Р…Р С• Р С•Р Т‘Р Р…Р С‘Р С Р В·Р В°Р С—РЎР‚Р С•РЎРѓР С•Р С.
	const q = `
		UPDATE tasks
		SET title = COALESCE($2, title),
		    done  = COALESCE($3, done),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, title, description, COALESCE(due_date::text, ''), done`

	var t service.Task
	err := r.db.QueryRow(q, id, title, done).
		Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done)
	if err == sql.ErrNoRows {
		return service.Task{}, false, nil
	}
	if err != nil {
		return service.Task{}, false, fmt.Errorf("update task: %w", err)
	}
	return t, true, nil
}

func (r *PostgresRepo) Delete(id string) (bool, error) {
	res, err := r.db.Exec(`DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("delete task: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ----- Search: Р В±Р ВµР В·Р С•Р С—Р В°РЎРѓР Р…РЎвЂ№Р в„– Р С‘ РЎС“РЎРЏР В·Р Р†Р С‘Р СРЎвЂ№Р в„– -----

// Search РІР‚вЂќ Р С—Р В°РЎР‚Р В°Р СР ВµРЎвЂљРЎР‚Р С‘Р В·Р С•Р Р†Р В°Р Р…Р Р…РЎвЂ№Р в„– Р В·Р В°Р С—РЎР‚Р С•РЎРѓ. Р вЂ™Р Р†Р С•Р Т‘ Р С—Р С•Р В»РЎРЉР В·Р С•Р Р†Р В°РЎвЂљР ВµР В»РЎРЏ Р СњР вЂў Р С‘Р Р…РЎвЂљР ВµРЎР‚Р С—РЎР‚Р ВµРЎвЂљР С‘РЎР‚РЎС“Р ВµРЎвЂљРЎРѓРЎРЏ
// Р С”Р В°Р С” РЎвЂЎР В°РЎРѓРЎвЂљРЎРЉ SQL: Р Т‘РЎР‚Р В°Р в„–Р Р†Р ВµРЎР‚ Р С—Р ВµРЎР‚Р ВµР Т‘Р В°РЎвЂРЎвЂљ Р ВµР С–Р С• Р С”Р В°Р С” Р В·Р Р…Р В°РЎвЂЎР ВµР Р…Р С‘Р Вµ Р С—Р В°РЎР‚Р В°Р СР ВµРЎвЂљРЎР‚Р В°.
func (r *PostgresRepo) Search(title string) ([]service.Task, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks WHERE title = $1`

	rows, err := r.db.Query(q, title)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

// SearchVulnerable РІР‚вЂќ Р СњР С’Р СљР вЂўР В Р вЂўР СњР СњР С› РЎС“РЎРЏР В·Р Р†Р С‘Р СР В°РЎРЏ РЎР‚Р ВµР В°Р В»Р С‘Р В·Р В°РЎвЂ Р С‘РЎРЏ Р Т‘Р В»РЎРЏ Р Т‘Р ВµР СР С•Р Р…РЎРѓРЎвЂљРЎР‚Р В°РЎвЂ Р С‘Р С‘.
// Р С™Р С•Р Р…Р С”Р В°РЎвЂљР ВµР Р…Р В°РЎвЂ Р С‘РЎРЏ Р Р†Р Р†Р С•Р Т‘Р В° Р С—Р С•Р В»РЎРЉР В·Р С•Р Р†Р В°РЎвЂљР ВµР В»РЎРЏ РЎРѓ SQL = Р С”Р В»Р В°РЎРѓРЎРѓР С‘РЎвЂЎР ВµРЎРѓР С”Р В°РЎРЏ SQL-Р С‘Р Р…РЎР‰Р ВµР С”РЎвЂ Р С‘РЎРЏ.
// Р СџР ВµР в„–Р В»Р С•Р В°Р Т‘ `' OR '1'='1` Р С—РЎР‚Р ВµР Р†РЎР‚Р В°РЎвЂљР С‘РЎвЂљ Р В·Р В°Р С—РЎР‚Р С•РЎРѓ Р Р†:
//
//	SELECT ... WHERE title = '' OR '1'='1'
//
// Р С‘ Р Р†Р ВµРЎР‚Р Р…РЎвЂРЎвЂљ Р вЂ™Р РЋР вЂў РЎРѓРЎвЂљРЎР‚Р С•Р С”Р С‘.
func (r *PostgresRepo) SearchVulnerable(title string) ([]service.Task, error) {
	q := "SELECT id, title, description, COALESCE(due_date::text, ''), done " +
		"FROM tasks WHERE title = '" + title + "'"

	rows, err := r.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("vulnerable search: %w", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

// scanTasks РІР‚вЂќ Р С•Р В±РЎвЂ°Р С‘Р в„– Р С—Р С•Р СР С•РЎвЂ°Р Р…Р С‘Р С” Р Т‘Р В»РЎРЏ РЎРѓРЎвЂљРЎР‚Р С•Р С”-РЎР‚Р ВµР В·РЎС“Р В»РЎРЉРЎвЂљР В°РЎвЂљР С•Р Р†.
func scanTasks(rows *sql.Rows) ([]service.Task, error) {
	result := make([]service.Task, 0)
	for rows.Next() {
		var t service.Task
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		result = append(result, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows: %w", err)
	}
	return result, nil
}
