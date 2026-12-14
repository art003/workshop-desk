package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/art003/workshop-desk/internal/model"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Filter struct {
	Status string
	Shop   string
	Query  string
}

type Store struct {
	db *sql.DB
}

func Open(driver, dsn string) (*Store, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS tickets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    number TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    shop TEXT NOT NULL,
    asset TEXT NOT NULL,
    priority TEXT NOT NULL,
    status TEXT NOT NULL,
    assignee TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS tickets_status_idx ON tickets(status);
CREATE INDEX IF NOT EXISTS tickets_shop_idx ON tickets(shop);
CREATE INDEX IF NOT EXISTS tickets_created_idx ON tickets(created_at);

CREATE TABLE IF NOT EXISTS ticket_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ticket_id INTEGER NOT NULL,
    kind TEXT NOT NULL,
    detail TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY(ticket_id) REFERENCES tickets(id)
);
CREATE INDEX IF NOT EXISTS events_ticket_idx ON ticket_events(ticket_id);
`)
	return err
}

func (s *Store) Stats(ctx context.Context) (model.Stats, error) {
	var st model.Stats
	day := time.Now().UTC().Format("2006-01-02")
	err := s.db.QueryRowContext(ctx, `
SELECT
  COALESCE(SUM(CASE WHEN status IN ('new','in_progress') THEN 1 ELSE 0 END), 0),
  COALESCE(SUM(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END), 0),
  COALESCE(SUM(CASE WHEN status = 'done' AND substr(updated_at,1,10) = ? THEN 1 ELSE 0 END), 0),
  COALESCE(SUM(CASE WHEN status = 'cancelled' THEN 1 ELSE 0 END), 0)
FROM tickets`, day).Scan(&st.Open, &st.InProgress, &st.DoneToday, &st.Cancelled)
	return st, err
}

func (s *Store) List(ctx context.Context, f Filter) ([]model.Ticket, error) {
	q := `SELECT id, number, title, shop, asset, priority, status, assignee, body, created_at, updated_at FROM tickets WHERE 1=1`
	args := []any{}
	if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, f.Status)
	}
	if f.Shop != "" {
		q += ` AND shop = ?`
		args = append(args, f.Shop)
	}
	if f.Query != "" {
		q += ` AND (title LIKE ? OR number LIKE ? OR asset LIKE ?)`
		like := "%" + f.Query + "%"
		args = append(args, like, like, like)
	}
	q += ` ORDER BY CASE status WHEN 'new' THEN 0 WHEN 'in_progress' THEN 1 WHEN 'done' THEN 2 ELSE 3 END, created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (model.Ticket, []model.Event, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, number, title, shop, asset, priority, status, assignee, body, created_at, updated_at
FROM tickets WHERE id = ?`, id)
	t, err := scanTicket(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Ticket{}, nil, ErrNotFound
	}
	if err != nil {
		return model.Ticket{}, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, ticket_id, kind, detail, created_at FROM ticket_events
WHERE ticket_id = ? ORDER BY id DESC`, id)
	if err != nil {
		return model.Ticket{}, nil, err
	}
	defer rows.Close()
	events := []model.Event{}
	for rows.Next() {
		var e model.Event
		var created string
		if err := rows.Scan(&e.ID, &e.TicketID, &e.Kind, &e.Detail, &created); err != nil {
			return model.Ticket{}, nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339, created)
		events = append(events, e)
	}
	return t, events, nil
}

type CreateInput struct {
	Title    string
	Shop     string
	Asset    string
	Priority string
	Assignee string
	Body     string
}

func (s *Store) Create(ctx context.Context, in CreateInput) (model.Ticket, error) {
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Shop) == "" || strings.TrimSpace(in.Asset) == "" {
		return model.Ticket{}, fmt.Errorf("%w: title, shop, asset required", ErrConflict)
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Ticket{}, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(ctx, `
INSERT INTO tickets(number, title, shop, asset, priority, status, assignee, body, created_at, updated_at)
VALUES('', ?, ?, ?, ?, 'new', ?, ?, ?, ?)`,
		in.Title, in.Shop, in.Asset, in.Priority, in.Assignee, in.Body, now, now)
	if err != nil {
		return model.Ticket{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.Ticket{}, err
	}
	number := fmt.Sprintf("ZD-%04d", id)
	if _, err := tx.ExecContext(ctx, `UPDATE tickets SET number = ? WHERE id = ?`, number, id); err != nil {
		return model.Ticket{}, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO ticket_events(ticket_id, kind, detail, created_at) VALUES(?, 'created', 'заявка создана', ?)`,
		id, now); err != nil {
		return model.Ticket{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Ticket{}, err
	}
	t, _, err := s.Get(ctx, id)
	return t, err
}

func (s *Store) SetStatus(ctx context.Context, id int64, status model.Status, detail string) (model.Ticket, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Ticket{}, err
	}
	defer tx.Rollback()

	var current string
	err = tx.QueryRowContext(ctx, `SELECT status FROM tickets WHERE id = ?`, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Ticket{}, ErrNotFound
	}
	if err != nil {
		return model.Ticket{}, err
	}
	if current == string(model.StatusCancelled) || current == string(model.StatusDone) {
		if status != model.Status(current) {
			return model.Ticket{}, fmt.Errorf("%w: closed ticket", ErrConflict)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, status, now, id); err != nil {
		return model.Ticket{}, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO ticket_events(ticket_id, kind, detail, created_at) VALUES(?, 'status', ?, ?)`,
		id, detail, now); err != nil {
		return model.Ticket{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Ticket{}, err
	}
	t, _, err := s.Get(ctx, id)
	return t, err
}

func (s *Store) SeedIfEmpty(ctx context.Context) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	samples := []CreateInput{
		{Title: "Утечка на фланце DN150", Shop: "Цех 4", Asset: "P-104 / насос", Priority: "high", Assignee: "Иванов", Body: "Капли по стыку после смены прокладки. Нужен обход и дожим шпилек."},
		{Title: "Не крутится задвижка на линии пара", Shop: "Цех 4", Asset: "ZV-18", Priority: "high", Assignee: "Петров", Body: "Штурвал клинит на 3/4 хода. Не силой."},
		{Title: "Поверка манометра на коллекторе", Shop: "КИПиА", Asset: "PI-22", Priority: "normal", Assignee: "Сафин", Body: "Срок поверки истёк 02.12. Пломба целая."},
		{Title: "Шум подшипника вентилятора", Shop: "Цех 2", Asset: "V-09", Priority: "normal", Assignee: "Юсупов", Body: "Свист на 1400 об/мин, вибрация на корпусе."},
		{Title: "Замена сальника на насосе П-12", Shop: "Цех 4", Asset: "P-12", Priority: "low", Assignee: "Иванов", Body: "Плановая, есть ЗИП на складе 12-А."},
		{Title: "Нет сигнала с датчика уровня", Shop: "КИПиА", Asset: "LT-7 / ёмкость Е-3", Priority: "high", Assignee: "Сафин", Body: "4-20 мА оборван. Кабель целый визуально."},
		{Title: "Трещина на изометрии SW-1001", Shop: "Цех 4", Asset: "линия SW-1001", Priority: "normal", Assignee: "Каримов", Body: "Сверить длину участка с ведомостью, лист 8."},
		{Title: "Промыть фильтр на всасе", Shop: "Цех 2", Asset: "P-03", Priority: "low", Assignee: "Юсупов", Body: "Перепад вырос до 0.4 бар."},
	}
	for _, in := range samples {
		t, err := s.Create(ctx, in)
		if err != nil {
			return err
		}
		switch t.ID {
		case 2, 6:
			if _, err := s.SetStatus(ctx, t.ID, model.StatusInProgress, "взяли в работу"); err != nil {
				return err
			}
		case 5, 8:
			if _, err := s.SetStatus(ctx, t.ID, model.StatusDone, "закрыто после обхода"); err != nil {
				return err
			}
		case 7:
			if _, err := s.SetStatus(ctx, t.ID, model.StatusCancelled, "дубль заявки ZD-0001"); err != nil {
				return err
			}
		}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTicket(sc rowScanner) (model.Ticket, error) {
	var t model.Ticket
	var created, updated string
	err := sc.Scan(&t.ID, &t.Number, &t.Title, &t.Shop, &t.Asset, &t.Priority, &t.Status, &t.Assignee, &t.Body, &created, &updated)
	if err != nil {
		return t, err
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, created)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return t, nil
}
