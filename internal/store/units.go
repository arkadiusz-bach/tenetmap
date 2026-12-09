package store

// Units are the project's model by services: services, their processes and threads, the functions each thread
// runs, the steps of each function, the exchanges between services and the scenarios that cross them. The System
// view of the interface draws them, and agents read them through get_units and propose a new version through put_units.
//
// Once a project moved into the System, the model lives in the map as its elements (system.go): get_units reads it
// from them and put_units turns a new version into a draft of the map. Until then the model is one JSON document per
// project with its own revision, in the table of models. Every element of the model has a fixed address (u-srv,
// t-srv-http, f-srv-http-claim, k-srv-http-claim-2, x-web-srv, w-zadanie, s-s1); a task pins to such an address with
// an anchor "unit:<address>", and a wiki page will embed a diagram with a block "unit:<address>".

import (
	"context"
	"regexp"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// UnitsMaxBytes limits the size of one model.
const UnitsMaxBytes = 2_000_000

// UnitAnchorPrefix starts a task anchor that names an element of the model instead of the map.
const UnitAnchorPrefix = "unit:"

// unitAddress is a fixed address of an element of the model: a letter for its kind, a dash and its id. The kinds are
// those the System view has pages for (src/system.mjs): service, thread, function, step, exchange, scenario and
// meeting point of threads; a process has none, so it is no address.
var unitAddress = regexp.MustCompile(`^unit:[uftkxws]-[A-Za-z0-9_.-]+$`)

// IsUnitAnchor is anchor of the form of a task anchor that names an element of the model by services
// (unit:k-srv-http-claim-2). Whether the element exists is AnchorExists: once the map holds the System, the address
// must be an element of it, and a task loses the anchor with the element as with any other.
func IsUnitAnchor(anchor string) bool { return unitAddress.MatchString(anchor) }

// Units is the model of a project with its revision. Once the map holds the System, the model is read from it
// (source "map", the revision of the map); until then from the table of models (source "table"). A project without
// a model answers revision 0 and an empty model.
func Units(ctx context.Context, projectID string) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if units := ElementsToUnits(List(data, "nodes"), List(data, "edges")); units != nil {
		units.Set("features", productFeatures(List(data, "nodes")))
		return py.NewDict("project_id", projectID, "revision", data.Value("revision"), "source", "map", "units", units), nil
	}
	var out py.Dict
	err = Transaction(ctx, false, func(tx *Tx) error {
		if _, err := Project(tx, projectID); err != nil {
			return err
		}
		row, err := Row(tx, "SELECT revision,updated_by,updated_at,body FROM project_units WHERE project_id=?", projectID)
		if err != nil {
			return err
		}
		out = py.NewDict("project_id", projectID, "revision", int64(0), "updated_by", nil, "updated_at", nil,
			"source", "table", "units", py.NewDict())
		if row == nil {
			return nil
		}
		body, err := LoadDict(py.Str(row.Value("body")))
		if err != nil {
			return err
		}
		out.Set("revision", row.Value("revision"))
		out.Set("updated_by", row.Value("updated_by"))
		out.Set("updated_at", row.Value("updated_at"))
		out.Set("units", body)
		return nil
	})
	return out, err
}

// PutUnits replaces the model of a project. expected is the revision the writer read (0 for a project without a
// model); a model saved by someone else in the meantime is a conflict. nil skips the check.
func PutUnits(ctx context.Context, projectID string, units, actor, expected any) (py.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	body, ok := units.(py.Dict)
	if !ok {
		return nil, invalid(ctx, "The model of services must be a JSON object.")
	}
	if err := checkUnits(ctx, body); err != nil {
		return nil, err
	}
	if err := checkExecutionFlow(ctx, body); err != nil {
		return nil, err
	}
	if errs, _ := CheckUnitStyle(ctx, body); len(errs) > 0 {
		return nil, styleRefusal(ctx, errs)
	}
	text := JSON(body)
	if len(text) > UnitsMaxBytes {
		return nil, invalid(ctx, "The model of services is larger than {limit} bytes.", i18n.P{"limit": UnitsMaxBytes})
	}
	var want int64 = -1
	if expected != nil {
		number, err := Revision(ctx, expected)
		if err != nil {
			return nil, err
		}
		want = number
	}
	err := Transaction(ctx, true, func(tx *Tx) error {
		if _, err := Project(tx, projectID); err != nil {
			return err
		}
		row, err := Row(tx, "SELECT revision FROM project_units WHERE project_id=?", projectID)
		if err != nil {
			return err
		}
		current := int64(0)
		if row != nil {
			current = py.IntOr(row.Value("revision"), 0)
		}
		if want >= 0 && want != current {
			return conflict(ctx, "The model of services is at revision {current}, not {expected}. Read it again and "+
				"apply your change to that version.", i18n.P{"current": current, "expected": want})
		}
		_, err = tx.Exec(`INSERT INTO project_units(project_id,revision,updated_by,updated_at,body) VALUES(?,?,?,?,?)
               ON CONFLICT(project_id) DO UPDATE SET revision=excluded.revision,updated_by=excluded.updated_by,
               updated_at=excluded.updated_at,body=excluded.body`, projectID, current+1, actor, Now(), text)
		return err
	})
	if err != nil {
		return nil, err
	}
	return Units(ctx, projectID)
}

// checkUnits checks the shape the views rely on: the lists are lists, and every element in them has an id.
func checkUnits(ctx context.Context, body py.Dict) error {
	for _, field := range []string{"services", "functions", "exchanges", "scenarios", "sync"} {
		value, ok := body.Get(field)
		if !ok || value == nil {
			continue
		}
		items, isList := value.([]any)
		if !isList {
			return invalid(ctx, "The field {field} of the model must be a list.", i18n.P{"field": field})
		}
		seen := map[string]bool{}
		for _, item := range items {
			d, isDict := item.(py.Dict)
			id := ""
			if isDict {
				id, _ = d.Value("id").(string)
			}
			if id == "" {
				return invalid(ctx, "Every element of {field} needs an id.", i18n.P{"field": field})
			}
			if seen[id] {
				return invalid(ctx, "The id {id} repeats in {field}.", i18n.P{"id": id, "field": field})
			}
			seen[id] = true
		}
	}
	return nil
}

// productFeatures are the map's own elements beside the System, the product functions: groups and steps of the
// map with the System addresses they are linked to (unit.system; none yet means they wait to be assigned).
// Assumptions, their collections, diagrams with what they hold and the System itself stay out.
func productFeatures(list []any) []any {
	nodes := Index(list)
	out := []any{}
	for _, node := range Dicts(list) {
		id := Str(node, "id")
		typ := Str(node, "type")
		if typ == "assumption" || typ == "diagram" || typ == "note" || id == SystemRoot || SystemTypes[typ] {
			continue
		}
		skip := IsAssumptionCollection(node)
		path := []any{}
		for _, parent := range ancestors(nodes, id) {
			p := Item(nodes, parent)
			if p == nil {
				// A parent that is not there (an old draft of the map can point at a removed element, T-35) is left
				// out of the path instead of failing the whole page.
				continue
			}
			if parent == SystemRoot || Str(p, "type") == "diagram" || IsAssumptionCollection(p) {
				skip = true
			}
			path = append(path, Get(p, "label"))
		}
		if skip {
			continue
		}
		var system any
		if unit, ok := node.Value("unit").(py.Dict); ok {
			if links, has := unit.Get("system"); has {
				system = ojson.Clone(links)
			}
		}
		out = append(out, py.NewDict("id", id, "label", node.Value("label"), "type", typ, "parent", node.Value("parent"),
			"path", path, "system", system))
	}
	return out
}
