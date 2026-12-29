package settings

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type MCPCall struct {
	ID, At, Service, Ms                   int64
	Client, Name, IP, Tool, Kind, Outcome string
}

func (s *Store) RecordMCP(ctx context.Context, c MCPCall) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO mcp_audit(at,client,name,ip,tool,service,kind,outcome,ms) VALUES(?,?,?,?,?,?,?,?,?)`, c.At, c.Client, c.Name, c.IP, c.Tool, c.Service, c.Kind, c.Outcome, c.Ms)
	return err
}

type MCPUsage struct {
	Count, At int64
	IP, Name  string
}
type MCPReport struct {
	Calls   []MCPCall
	Clients map[string]MCPUsage
	Today   int64
	Total   int
	More    bool
}

func (s *Store) MCPAudit(ctx context.Context, q url.Values) (MCPReport, error) {
	out := MCPReport{Calls: []MCPCall{}, Clients: map[string]MCPUsage{}}
	now := s.Now(ctx)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	rows, e := s.db.QueryContext(ctx, `SELECT a.client,a.name,a.ip,a.at,x.n,x.today FROM mcp_audit a JOIN
 (SELECT max(id) last_id,count(*) n,sum(at>=?) today FROM mcp_audit GROUP BY client) x ON a.id=x.last_id`, today)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var u MCPUsage
		var key string
		var n int64
		if e = rows.Scan(&key, &u.Name, &u.IP, &u.At, &u.Count, &n); e != nil {
			return out, e
		}
		out.Clients[key] = u
		out.Today += n
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if q.Get("summary") == "1" {
		return out, nil
	}
	sql := "SELECT id,at,client,name,ip,tool,service,kind,outcome,ms FROM mcp_audit WHERE 1=1"
	args := []any{}
	for _, k := range []string{"client", "tool", "service", "kind", "outcome", "from", "to", "before"} {
		if v := q.Get(k); v != "" {
			expr := k + "=?"
			switch k {
			case "from":
				expr = "at>=?"
			case "to":
				expr = "at<=?"
			case "before":
				expr = "id<?"
			}
			sql += " AND " + expr
			args = append(args, v)
		}
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 25
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	offset = max(0, min(50000, offset))
	if e = s.db.QueryRowContext(ctx, "SELECT COUNT(*) "+sql[strings.Index(sql, "FROM mcp_audit"):], args...).Scan(&out.Total); e != nil {
		return out, e
	}
	rows, e = s.db.QueryContext(ctx, sql+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, limit+1, offset)...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var c MCPCall
		if e = rows.Scan(&c.ID, &c.At, &c.Client, &c.Name, &c.IP, &c.Tool, &c.Service, &c.Kind, &c.Outcome, &c.Ms); e != nil {
			return out, e
		}
		if len(out.Calls) == limit {
			out.More = true
			break
		}
		out.Calls = append(out.Calls, c)
	}
	return out, rows.Err()
}
