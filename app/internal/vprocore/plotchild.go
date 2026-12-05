package vprocore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

type ChildField struct {
	Member string `json:"-" yaml:"-"`
	Column string `json:"-" yaml:"-"`
}

// ChildFields — Verified against packaged XL ControlSource bindings and Sample SQLite/Access
// definitions. PH aliases HumusFormpH; VonPost matches stored lowercase vonPost.
// Cultural/Other and abundance flags in Veg are integers, not booleans.
var ChildFields = map[string][]ChildField{
	"Veg": {
		{"Species", "Species"}, {"Layer", "Layer"},
		{"Cover1", "Cover1"}, {"Cover2", "Cover2"}, {"Cover3", "Cover3"}, {"TotalA", "TotalA"},
		{"Cover4", "Cover4"}, {"Cover5", "Cover5"}, {"Cover5a", "Cover5a"},
		{"Cover5b", "Cover5b"}, {"Cover5c", "Cover5c"}, {"TotalB", "TotalB"},
		{"Cover6", "Cover6"}, {"Cover7", "Cover7"}, {"Cover8", "Cover8"},
		{"Cover9", "Cover9"}, {"Cover10", "Cover10"}, {"Collected", "Collected"},
		{"Height1", "Height1"}, {"Height2", "Height2"}, {"Height3", "Height3"},
		{"Height4", "Height4"}, {"Height5", "Height5"}, {"Height6", "Height6"},
		{"LL", "LL"}, {"AF", "AF"}, {"DC", "DC"}, {"UT", "UT"}, {"VI", "VI"},
		{"PV", "PV"}, {"PG", "PG"}, {"FFA", "FFA"},
		{"Cultural1", "Cultural1"}, {"Cultural2", "Cultural2"},
		{"Other1", "Other1"}, {"Other2", "Other2"},
	},
	"Humus": {
		{"Horizon", "Horizon"}, {"UpperDepth", "UpperDepth"}, {"LowerDepth", "LowerDepth"},
		{"PH", "HumusFormpH"}, {"Comment", "Comment"},
		{"HumusStructureDegree", "HumusStructureDegree"}, {"HumusStructureKind", "HumusStructureKind"},
		{"MycelAbundance", "MycelAbundance"}, {"FecalAbundance", "FecalAbundance"},
		{"RootsAbundance", "RootsAbundance"}, {"RootsSize", "RootsSize"}, {"VonPost", "vonPost"},
	},
	"Mineral": {
		{"Horizon", "Horizon"}, {"UpperDepth", "UpperDepth"}, {"LowerDepth", "LowerDepth"},
		{"Texture", "Texture"}, {"Colour", "Colour"}, {"Comments", "Comments"},
		{"PitDepthLimit", "PitDepthLimit"}, {"ASP", "ASP"},
		{"PercentCoarseFragsGravel", "PercentCoarseFragsGravel"},
		{"PercentCoarseFragsCobbles", "PercentCoarseFragsCobbles"},
		{"PercentCoarseFragsStones", "PercentCoarseFragsStones"},
		{"PercentCoarseFragsTotal", "PercentCoarseFragsTotal"},
		{"PercentCoarseFragsShape", "PercentCoarseFragsShape"},
		{"RootsAbundance", "RootsAbundance"}, {"RootsSize", "RootsSize"},
		{"MineralStructureClass", "MineralStructureClass"}, {"MineralStructureKind", "MineralStructureKind"},
		{"MineralFormpH", "MineralFormpH"},
	},
	"Other": {
		{"DataName", "DataName"}, {"DataItem", "DataItem"},
		{"UserItem1", "UserItem1"}, {"UserItem2", "UserItem2"}, {"UserItem3", "UserItem3"},
		{"UserFlag1", "UserFlag1"}, {"UserFlag2", "UserFlag2"}, {"UserFlag3", "UserFlag3"},
	},
}

var ChildLegacyFields = map[string]int{"Veg": 18, "Humus": 5, "Mineral": 6, "Other": 2}

// ChildPresence — Existing properties retain replacement semantics. For newly mapped fields,
// omitted legacy JSON/Go payloads preserve stored values; explicit JSON null or
// nil on a loaded record clears them. Non-nil Go values are always supplied.
func ChildPresence(record any) map[string]bool {
	switch r := record.(type) {
	case VegRecord:
		return r.childPresent
	case HumusRecord:
		return r.childPresent
	case MineralRecord:
		return r.childPresent
	case OtherRecord:
		return r.childPresent
	}
	return nil
}

func SetChildPresence(record any, present map[string]bool) {
	switch r := record.(type) {
	case *VegRecord:
		r.childPresent = present
	case *HumusRecord:
		r.childPresent = present
	case *MineralRecord:
		r.childPresent = present
	case *OtherRecord:
		r.childPresent = present
	}
}

func ChildJSONKey(value reflect.Value, field ChildField) string {
	member, _ := value.Type().FieldByName(field.Member)
	return strings.Split(member.Tag.Get("json"), ",")[0]
}

func decodeChildJSON(data []byte, record any) (map[string]bool, error) {
	if err := sqlutil.DecodeStrictJSON(data, record, sqlutil.StrictJSONOptions{AllowUnknownFields: true}); err != nil {
		return nil, err
	}
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(data, &properties); err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(properties))
	for key := range properties {
		name := key
		fields := reflect.TypeOf(record).Elem()
		for i := 0; i < fields.NumField(); i++ {
			tag := strings.Split(fields.Field(i).Tag.Get("json"), ",")[0]
			if tag != "" && strings.EqualFold(key, tag) {
				name = tag
				break
			}
		}
		present[strings.ToLower(name)] = true
	}
	return present, nil
}

func (r *VegRecord) UnmarshalJSON(data []byte) error {
	type plain VegRecord
	if err := sqlutil.ValidateJSONTextProperties(data, vegetationTextJSONNames); err != nil {
		return err
	}
	var decoded plain
	present, err := decodeChildJSON(data, &decoded)
	if err != nil {
		return err
	}
	*r = VegRecord(decoded)
	r.childPresent = present
	return nil
}

func (r *HumusRecord) UnmarshalJSON(data []byte) error {
	type plain HumusRecord
	if err := sqlutil.ValidateJSONTextProperties(data, SoilChildJSONTextNames("Humus", HumusRecord{})); err != nil {
		return err
	}
	var decoded plain
	present, err := decodeChildJSON(data, &decoded)
	if err != nil {
		return err
	}
	*r = HumusRecord(decoded)
	r.childPresent = present
	return nil
}

func (r *MineralRecord) UnmarshalJSON(data []byte) error {
	type plain MineralRecord
	if err := sqlutil.ValidateJSONTextProperties(data, SoilChildJSONTextNames("Mineral", MineralRecord{})); err != nil {
		return err
	}
	var decoded plain
	present, err := decodeChildJSON(data, &decoded)
	if err != nil {
		return err
	}
	*r = MineralRecord(decoded)
	r.childPresent = present
	return nil
}

func (r *OtherRecord) UnmarshalJSON(data []byte) error {
	type plain OtherRecord
	if err := sqlutil.ValidateJSONTextProperties(data, otherTextJSONNames); err != nil {
		return err
	}
	var decoded plain
	present, err := decodeChildJSON(data, &decoded)
	if err != nil {
		return err
	}
	*r = OtherRecord(decoded)
	r.childPresent = present
	return nil
}

func ChildCapabilities(db sqlutil.HeaderDB, project, kind string) (map[string]bool, error) {
	if !ProjectNamePattern.MatchString(project) {
		return nil, errors.New("invalid project name")
	}
	rows, err := db.Query(`PRAGMA table_info(` + QuoteHeaderIdentifier(project+"_"+kind) + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var def sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &def, &pk); err != nil {
			return nil, err
		}
		columns[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !columns["id"] || !columns["plotnumber"] {
		return nil, fmt.Errorf("%s is missing verified ID/PlotNumber identity columns", kind)
	}
	return columns, nil
}

func (s *PlotService) childCapabilities(db sqlutil.HeaderDB, project, kind string) (map[string]bool, error) {
	if coordinator := s.activeSqliteContext(); coordinator != nil {
		return coordinator.CachedChildCapabilities(db, project, kind)
	}
	return ChildCapabilities(db, project, kind)
}

func childDTOCapabilities(kind string, caps map[string]bool) (map[string]bool, error) {
	var record any
	switch kind {
	case "Veg":
		record = VegRecord{}
	case "Humus":
		record = HumusRecord{}
	case "Mineral":
		record = MineralRecord{}
	case "Other":
		record = OtherRecord{}
	default:
		return nil, fmt.Errorf("unsupported child kind %q", kind)
	}
	result := map[string]bool{"id": true, "plotNumber": true}
	value := reflect.ValueOf(record)
	for _, field := range ChildFields[kind] {
		result[ChildJSONKey(value, field)] = caps[strings.ToLower(field.Column)]
	}
	return result, nil
}

// GetChildCapabilities reports exact DTO property support, without schema alias
// guessing. Unbound stored columns are not advertised as editable properties.
func (s *PlotService) GetChildCapabilities(kind string) (map[string]bool, error) {
	switch kind {
	case "Veg", "Humus", "Mineral", "Other":
	default:
		return nil, fmt.Errorf("unsupported child kind %q", kind)
	}
	db, project, release, err := s.GetActiveReadDB()
	if err != nil {
		return nil, err
	}
	defer release()
	caps, err := s.childCapabilities(s.ReadDB(db), project, kind)
	if err != nil {
		return nil, err
	}
	return childDTOCapabilities(kind, caps)
}

func queryChildRecords[T any](db sqlutil.HeaderDB, project, kind, plot string, caps map[string]bool) ([]T, error) {
	columns := []string{`"ID"`, `"PlotNumber"`}
	recordType := reflect.ValueOf(new(T)).Elem()
	var fields []ChildField
	for _, field := range ChildFields[kind] {
		if caps[strings.ToLower(field.Column)] {
			fields = append(fields, field)
			columns = append(columns, headerReadColumn(QuoteHeaderIdentifier(field.Column), recordType.FieldByName(field.Member)))
		}
	}
	order := `"ID"`
	if kind == "Veg" && caps["species"] {
		order = `"Species"`
	} else if caps["upperdepth"] {
		switch kind {
		case "Humus":
			order = `"UpperDepth" DESC, "ID"`
			if caps["horizon"] { // wetland Of/Om/Oh read downward (ASC) after upland L/F/H (DESC)
				order = HumusOrderBySQL(`"Horizon"`, `"UpperDepth"`) + `, "ID"`
			}
		case "Mineral":
			order = `"UpperDepth", "ID"`
		}
	}
	rows, err := db.Query(`SELECT `+strings.Join(columns, ",")+` FROM `+
		QuoteHeaderIdentifier(project+"_"+kind)+` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+` ORDER BY `+order, plot, plot)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []T
	for rows.Next() {
		var record T
		value := reflect.ValueOf(&record).Elem()
		var id sql.NullInt64
		destinations := []any{&id, value.FieldByName("PlotNumber").Addr().Interface()}
		present := map[string]bool{}
		for _, field := range fields {
			destinations = append(destinations, value.FieldByName(field.Member).Addr().Interface())
			present[strings.ToLower(ChildJSONKey(value, field))] = true
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		if !id.Valid {
			detail := ""
			if kind == "Veg" {
				detail = fmt.Sprintf(" species %q", value.FieldByName("Species").String())
			}
			return nil, &childNullIdentityError{kind: kind, plot: plot, detail: detail}
		}
		value.FieldByName("ID").SetInt(id.Int64)
		SetChildPresence(&record, present)
		records = append(records, record)
	}
	return records, rows.Err()
}

func listChildRecords[T any](s *PlotService, kind, plot string) ([]T, error) {
	db, project, release, err := s.GetActiveReadDB()
	if err != nil {
		return nil, err
	}
	defer release()
	reader := s.ReadDB(db)
	caps, err := s.childCapabilities(reader, project, kind)
	if err != nil {
		return nil, err
	}
	return queryChildRecords[T](reader, project, kind, plot, caps)
}

func ChildValue(record reflect.Value, field ChildField) any {
	value := record.FieldByName(field.Member)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		return value.Elem().Interface()
	}
	return value.Interface()
}

func ChildParent(tx *sql.Tx, project, plot string) error {
	for _, identity := range []struct{ table, key string }{{"Env", "PlotNumber"}, {"Admin", "Plot"}} {
		var count int
		err := tx.QueryRow(`SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_"+identity.table)+
			` WHERE `+ExactTextPlotPredicate(QuoteHeaderIdentifier(identity.key)), plot, plot).Scan(&count)
		if err != nil {
			return err
		}

		if count != 1 {
			return fmt.Errorf("plot %q requires exactly one Env and Admin parent", plot)
		}
	}
	return nil
}

func RequireChildIdentity(tx *sql.Tx, table, kind, plot string, id int64) error {
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+` AND "ID" = ?`, plot, plot, id).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("%s record in Plot %s was modified or removed (found %d matching rows); reload the plot before saving", kind, plot, count)
	}
	return nil
}
