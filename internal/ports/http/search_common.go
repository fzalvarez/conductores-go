package http

import (
	"fmt"
	"net/http"
	"strconv"
)

type SearchFilters struct {
	Sex             *string
	MinAge          *int
	MaxAge          *int
	LicenseCategory *string
	MinExp          *int
	MaxExp          *int
	Availability    *string
}

func ParseSearchFilters(r *http.Request) (SearchFilters, error) {
	q := r.URL.Query()

	var f SearchFilters

	// sex
	if s := q.Get("sex"); s != "" {
		if s != "M" && s != "F" && s != "X" {
			return f, fmt.Errorf("invalid sex")
		}
		f.Sex = &s
	}

	// age
	if v := q.Get("min_age"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, fmt.Errorf("invalid min_age")
		}
		f.MinAge = &n
	}
	if v := q.Get("max_age"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, fmt.Errorf("invalid max_age")
		}
		f.MaxAge = &n
	}
	if f.MinAge != nil && f.MaxAge != nil && *f.MinAge > *f.MaxAge {
		return f, fmt.Errorf("min_age > max_age")
	}

	// license category
	if s := q.Get("license_category"); s != "" {
		f.LicenseCategory = &s
	}

	// exp
	if v := q.Get("min_exp"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, fmt.Errorf("invalid min_exp")
		}
		f.MinExp = &n
	}
	if v := q.Get("max_exp"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, fmt.Errorf("invalid max_exp")
		}
		f.MaxExp = &n
	}
	if f.MinExp != nil && f.MaxExp != nil && *f.MinExp > *f.MaxExp {
		return f, fmt.Errorf("min_exp > max_exp")
	}

	// availability
	if s := q.Get("availability"); s != "" {
		if s != "available" && s != "not_looking" && s != "open_to_offers" {
			return f, fmt.Errorf("invalid availability")
		}
		f.Availability = &s
	}

	return f, nil
}

// SQLWhere devuelve WHERE con placeholders fijos $1..$7 + args en el mismo orden.
// Orden args:
// $1 sex, $2 min_age, $3 max_age, $4 license_category, $5 min_exp, $6 max_exp, $7 availability
func (f SearchFilters) SQLWhere() (string, []any) {
	where := `
WHERE 1=1
  AND ($1::text IS NULL OR d.sex = $1)
  AND ($2::int  IS NULL OR d.age_years >= $2)
  AND ($3::int  IS NULL OR d.age_years <= $3)
  AND ($4::text IS NULL OR p.license_category = $4)
  AND ($5::int  IS NULL OR COALESCE(p.experience_years,0) >= $5)
  AND ($6::int  IS NULL OR COALESCE(p.experience_years,0) <= $6)
  AND ($7::text IS NULL OR d.availability_status = $7)
`

	args := []any{nil, nil, nil, nil, nil, nil, nil}
	if f.Sex != nil {
		args[0] = *f.Sex
	}
	if f.MinAge != nil {
		args[1] = *f.MinAge
	}
	if f.MaxAge != nil {
		args[2] = *f.MaxAge
	}
	if f.LicenseCategory != nil {
		args[3] = *f.LicenseCategory
	}
	if f.MinExp != nil {
		args[4] = *f.MinExp
	}
	if f.MaxExp != nil {
		args[5] = *f.MaxExp
	}
	if f.Availability != nil {
		args[6] = *f.Availability
	}
	return where, args
}

// SQLWhereForIndex devuelve WHERE con placeholders fijos $1..$7, pero apuntando a driver_search_index alias "s".
// Orden args: igual que SQLWhere()
func (f SearchFilters) SQLWhereForIndex() (string, []any) {
	where := `
WHERE 1=1
  AND ($1::text IS NULL OR s.sex = $1)
  AND ($2::int  IS NULL OR s.age_years >= $2)
  AND ($3::int  IS NULL OR s.age_years <= $3)
  AND ($4::text IS NULL OR s.license_category = $4)
  AND ($5::int  IS NULL OR s.experience_years >= $5)
  AND ($6::int  IS NULL OR s.experience_years <= $6)
  AND ($7::text IS NULL OR s.availability_status = $7)
`

	args := []any{nil, nil, nil, nil, nil, nil, nil}
	if f.Sex != nil {
		args[0] = *f.Sex
	}
	if f.MinAge != nil {
		args[1] = *f.MinAge
	}
	if f.MaxAge != nil {
		args[2] = *f.MaxAge
	}
	if f.LicenseCategory != nil {
		args[3] = *f.LicenseCategory
	}
	if f.MinExp != nil {
		args[4] = *f.MinExp
	}
	if f.MaxExp != nil {
		args[5] = *f.MaxExp
	}
	if f.Availability != nil {
		args[6] = *f.Availability
	}
	return where, args
}

func qInt(r *http.Request, key string, def int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
