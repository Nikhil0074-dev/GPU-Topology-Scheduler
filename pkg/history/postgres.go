package history

import (
	"database/sql"
	"log"

	_ "github.com/lib/pq"
)

// Log is implemented by the file store and by PostgreSQL.
type Log interface {
	Add(Record) error
	List() []Record
}

type Postgres struct{ db *sql.DB }

func OpenPostgres(url string) (*Postgres, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS placements
		(id text PRIMARY KEY, time timestamptz NOT NULL, pod text NOT NULL, decision text NOT NULL)`)
	return &Postgres{db}, err
}

func (p *Postgres) Add(r Record) error {
	_, err := p.db.Exec(`INSERT INTO placements VALUES ($1,$2,$3,$4) ON CONFLICT (id) DO NOTHING`, r.ID, r.Time, r.Pod, r.Decision)
	return err
}

// List returns the latest 500 records, oldest first.
func (p *Postgres) List() []Record {
	out := []Record{}
	rows, err := p.db.Query(`SELECT * FROM (SELECT * FROM placements ORDER BY time DESC LIMIT 500) t ORDER BY time`)
	if err != nil {
		log.Print(err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ID, &r.Time, &r.Pod, &r.Decision); err == nil {
			out = append(out, r)
		}
	}
	return out
}
