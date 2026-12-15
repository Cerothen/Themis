package api

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/rules"
)

// Scope is what the signed-in guardian may see: everything (admins) or their linked children.
type Scope struct {
	All      bool
	Children map[string]bool
}

// Has reports whether the guardian may see this child.
func (sc Scope) Has(childID string) bool { return sc.All || sc.Children[childID] }

// List returns the linked children, or nil for everything.
func (sc Scope) List() []string {
	if sc.All {
		return nil
	}
	out := make([]string, 0, len(sc.Children))
	for id := range sc.Children {
		out = append(out, id)
	}
	return out
}

func (s *Server) linkedChildren(ctx context.Context, guardianID string) ([]string, error) {
	rows, err := s.d.DB.QueryContext(ctx, `SELECT child_id FROM guardian_child WHERE guardian_id = ? ORDER BY child_id`, guardianID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// scope returns the caller's scope. Call after requireRole.
func (s *Server) scope(ctx context.Context) (Scope, error) {
	p := auth.FromContext(ctx)
	if p == nil {
		return Scope{}, huma.Error401Unauthorized("sign in required")
	}
	if p.Role == auth.RoleAdmin {
		return Scope{All: true}, nil
	}
	ids, err := s.linkedChildren(ctx, p.GuardianID)
	if err != nil {
		return Scope{}, err
	}
	sc := Scope{Children: map[string]bool{}}
	for _, id := range ids {
		sc.Children[id] = true
	}
	return sc, nil
}

// requireChild fails with 404 when the caller may not see the child, so its existence isn't revealed.
func (s *Server) requireChild(ctx context.Context, childID string) error {
	sc, err := s.scope(ctx)
	if err != nil {
		return err
	}
	if !sc.Has(childID) {
		return huma.Error404NotFound("not found")
	}
	return nil
}

// deviceChildren lists the children linked to a device: its assignment and its latest report.
func (s *Server) deviceChildren(ctx context.Context, deviceID string) (map[string]bool, error) {
	rows, err := s.d.DB.QueryContext(ctx, `SELECT child_id FROM device_assignment_child WHERE device_id = ?
		UNION SELECT default_child_id FROM device_assignment WHERE device_id = ? AND default_child_id IS NOT NULL
		UNION SELECT child_id FROM device_now WHERE device_id = ? AND child_id IS NOT NULL`, deviceID, deviceID, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// requireDeviceScope fails with 404 when no child the caller looks after uses the device.
func (s *Server) requireDeviceScope(ctx context.Context, deviceID string) error {
	sc, err := s.scope(ctx)
	if err != nil || sc.All {
		return err
	}
	kids, err := s.deviceChildren(ctx, deviceID)
	if err != nil {
		return err
	}
	for id := range kids {
		if sc.Children[id] {
			return nil
		}
	}
	return huma.Error404NotFound("not found")
}

// kids turns an optional child filter into what the caller may see.
func (s *Server) kids(ctx context.Context, child string) (rules.Kids, error) {
	sc, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	if child != "" {
		if !sc.Has(child) {
			return nil, huma.Error404NotFound("not found")
		}
		return rules.Kids{child}, nil
	}
	if sc.All {
		return nil, nil
	}
	return rules.Kids(sc.List()), nil
}

// seesSchedule reports whether the caller looks after any child the schedule applies to.
func (s *Server) seesSchedule(ctx context.Context, sch *rules.Schedule) (bool, error) {
	sc, err := s.scope(ctx)
	if err != nil {
		return false, err
	}
	for _, id := range sch.ChildIDs {
		if sc.Has(id) {
			return true, nil
		}
	}
	return sc.All, nil
}
