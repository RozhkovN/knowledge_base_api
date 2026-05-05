package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	db *pgxpool.Pool
}

func NewServer(db *pgxpool.Pool) *Server {
	return &Server{db: db}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		ExposedHeaders:   []string{"*"},
		AllowCredentials: false,
		MaxAge:           86400,
	}))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/tree", s.getTree)
		r.Post("/import/hierarchy", s.importHierarchy)

		r.Route("/directions", func(r chi.Router) {
			r.Get("/", s.listDirections)
			r.Post("/", s.createDirection)
			r.Post("/bulk", s.bulkUpsertDirections)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getDirection)
				r.Put("/", s.updateDirection)
				r.Delete("/", s.deleteDirection)
			})
		})

		r.Route("/specializations", func(r chi.Router) {
			r.Get("/", s.listSpecializations)
			r.Post("/", s.createSpecialization)
			r.Post("/bulk", s.bulkUpsertSpecializations)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getSpecialization)
				r.Put("/", s.updateSpecialization)
				r.Delete("/", s.deleteSpecialization)
			})
		})

		r.Route("/semesters", func(r chi.Router) {
			r.Get("/", s.listSemesters)
			r.Post("/", s.createSemester)
			r.Post("/bulk", s.bulkUpsertSemesters)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getSemester)
				r.Put("/", s.updateSemester)
				r.Delete("/", s.deleteSemester)
			})
		})

		r.Route("/disciplines", func(r chi.Router) {
			r.Get("/", s.listDisciplines)
			r.Post("/", s.createDiscipline)
			r.Post("/bulk", s.bulkUpsertDisciplines)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getDiscipline)
				r.Put("/", s.updateDiscipline)
				r.Delete("/", s.deleteDiscipline)
			})
		})

		r.Route("/competencies", func(r chi.Router) {
			r.Get("/", s.listCompetencies)
			r.Post("/", s.createCompetency)
			r.Post("/bulk", s.bulkUpsertCompetencies)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", s.getCompetency)
				r.Put("/", s.updateCompetency)
				r.Delete("/", s.deleteCompetency)
			})
		})
	})

	return r
}

type Direction struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

type Specialization struct {
	ID          string `json:"id,omitempty"`
	DirectionID string `json:"directionId"`
	Name        string `json:"name"`
}

type Semester struct {
	ID               string `json:"id,omitempty"`
	SpecializationID string `json:"specializationId"`
	Number           int    `json:"number"`
}

type Discipline struct {
	ID          string `json:"id,omitempty"`
	SemesterID  string `json:"semesterId"`
	Name        string `json:"name"`
	Annotation  string `json:"annotation"`
	Description string `json:"description"`
}

type Competency struct {
	ID             string `json:"id,omitempty"`
	DisciplineID   string `json:"disciplineId"`
	Code           string `json:"code"`
	CompetenceType int    `json:"competenceType"`
	Description    string `json:"description"`
	Knowledge      string `json:"knowledge"`
	Skills         string `json:"skills"`
	Ownership      string `json:"ownership"`
}

type TreeDirection struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Specializations []TreeSpecialization `json:"specializations"`
}

type TreeSpecialization struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Semesters []TreeSemester `json:"semesters"`
}

type TreeSemester struct {
	ID          string           `json:"id"`
	Number      int              `json:"number"`
	Disciplines []TreeDiscipline `json:"disciplines"`
}

type TreeDiscipline struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Annotation   string           `json:"annotation"`
	Description  string           `json:"description"`
	Competencies []TreeCompetency `json:"competencies"`
}

type TreeCompetency struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	CompetenceType int    `json:"competenceType"`
	Description    string `json:"description"`
	Knowledge      string `json:"knowledge"`
	Skills         string `json:"skills"`
	Ownership      string `json:"ownership"`
}

type ImportPayload struct {
	Directions []TreeDirection `json:"directions"`
}

func parseUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid uuid: %w", err)
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func readJSON(r *http.Request, target any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	return nil
}

func dbErr(err error) (int, map[string]any) {
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, map[string]any{"error": "not found"}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			return http.StatusConflict, map[string]any{"error": "duplicate entity", "detail": pgErr.Detail}
		}
		if pgErr.Code == "23503" {
			return http.StatusBadRequest, map[string]any{"error": "invalid relation", "detail": pgErr.Detail}
		}
	}
	return http.StatusInternalServerError, map[string]any{"error": "internal error"}
}

func trim(s string) string {
	return strings.TrimSpace(s)
}

func (s *Server) getTree(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.db.Query(ctx, `
		SELECT 
			d.id, d.name,
			sp.id, sp.name,
			se.id, se.number,
			di.id, di.name, di.annotation, di.description,
			c.id, c.code, c.competence_type, c.description, c.knowledge, c.skills, c.ownership
		FROM directions d
		LEFT JOIN specializations sp ON sp.direction_id = d.id
		LEFT JOIN semesters se ON se.specialization_id = sp.id
		LEFT JOIN disciplines di ON di.semester_id = se.id
		LEFT JOIN competencies c ON c.discipline_id = di.id
		ORDER BY d.name, sp.name, se.number, di.name, c.code`)
	if err != nil {
		code, payload := dbErr(err)
		writeJSON(w, code, payload)
		return
	}
	defer rows.Close()

	dMap := map[string]*TreeDirection{}
	spMap := map[string]*TreeSpecialization{}
	seMap := map[string]*TreeSemester{}
	diMap := map[string]*TreeDiscipline{}

	for rows.Next() {
		var (
			dID, dName                                              string
			spID, spName                                            *string
			seID                                                    *string
			seNumber                                                *int
			diID, diName, diAnnotation, diDescription               *string
			cID, cCode, cDescription, cKnowledge, cSkills, cOwn    *string
			cType                                                   *int
		)

		if err := rows.Scan(
			&dID, &dName,
			&spID, &spName,
			&seID, &seNumber,
			&diID, &diName, &diAnnotation, &diDescription,
			&cID, &cCode, &cType, &cDescription, &cKnowledge, &cSkills, &cOwn,
		); err != nil {
			code, payload := dbErr(err)
			writeJSON(w, code, payload)
			return
		}

		dir, ok := dMap[dID]
		if !ok {
			dir = &TreeDirection{ID: dID, Name: dName}
			dMap[dID] = dir
		}

		if spID == nil {
			continue
		}
		spec, ok := spMap[*spID]
		if !ok {
			spec = &TreeSpecialization{ID: *spID, Name: derefStr(spName)}
			spMap[*spID] = spec
			dir.Specializations = append(dir.Specializations, *spec)
		}

		if seID == nil {
			continue
		}
		sem, ok := seMap[*seID]
		if !ok {
			sem = &TreeSemester{ID: *seID, Number: derefInt(seNumber)}
			seMap[*seID] = sem
			spec.Semesters = append(spec.Semesters, *sem)
		}

		if diID == nil {
			continue
		}
		disc, ok := diMap[*diID]
		if !ok {
			disc = &TreeDiscipline{
				ID:          *diID,
				Name:        derefStr(diName),
				Annotation:  derefStr(diAnnotation),
				Description: derefStr(diDescription),
			}
			diMap[*diID] = disc
			sem.Disciplines = append(sem.Disciplines, *disc)
		}

		if cID != nil {
			disc.Competencies = append(disc.Competencies, TreeCompetency{
				ID:             *cID,
				Code:           derefStr(cCode),
				CompetenceType: derefInt(cType),
				Description:    derefStr(cDescription),
				Knowledge:      derefStr(cKnowledge),
				Skills:         derefStr(cSkills),
				Ownership:      derefStr(cOwn),
			})
		}

		seMap[*seID] = sem
		spMap[*spID] = spec
		dMap[dID] = dir
	}

	out := make([]TreeDirection, 0, len(dMap))
	for _, v := range dMap {
		// refresh nested values after pointer mutations above
		fixedSpecs := make([]TreeSpecialization, 0, len(v.Specializations))
		for _, sp := range v.Specializations {
			realSp := spMap[sp.ID]
			fixedSems := make([]TreeSemester, 0, len(realSp.Semesters))
			for _, se := range realSp.Semesters {
				realSe := seMap[se.ID]
				fixedDiscs := make([]TreeDiscipline, 0, len(realSe.Disciplines))
				for _, di := range realSe.Disciplines {
					fixedDiscs = append(fixedDiscs, *diMap[di.ID])
				}
				realSe.Disciplines = fixedDiscs
				fixedSems = append(fixedSems, *realSe)
			}
			realSp.Semesters = fixedSems
			fixedSpecs = append(fixedSpecs, *realSp)
		}
		v.Specializations = fixedSpecs
		out = append(out, *v)
	}

	writeJSON(w, http.StatusOK, map[string]any{"directions": out})
}

func (s *Server) importHierarchy(w http.ResponseWriter, r *http.Request) {
	var payload ImportPayload
	if err := readJSON(r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json", "detail": err.Error()})
		return
	}

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		code, body := dbErr(err)
		writeJSON(w, code, body)
		return
	}
	defer tx.Rollback(ctx)

	for i, d := range payload.Directions {
		if trim(d.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "direction name is required", "index": i})
			return
		}
		var directionID string
		err := tx.QueryRow(ctx, `
			INSERT INTO directions(name)
			VALUES($1)
			ON CONFLICT (name) DO UPDATE SET updated_at = now()
			RETURNING id`, trim(d.Name)).Scan(&directionID)
		if err != nil {
			code, body := dbErr(err)
			writeJSON(w, code, body)
			return
		}

		for j, sp := range d.Specializations {
			if trim(sp.Name) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "specialization name is required", "directionIndex": i, "index": j})
				return
			}
			var specID string
			err := tx.QueryRow(ctx, `
				INSERT INTO specializations(direction_id, name)
				VALUES($1, $2)
				ON CONFLICT (direction_id, name) DO UPDATE SET updated_at = now()
				RETURNING id`, directionID, trim(sp.Name)).Scan(&specID)
			if err != nil {
				code, body := dbErr(err)
				writeJSON(w, code, body)
				return
			}

			for k, se := range sp.Semesters {
				if se.Number <= 0 {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "semester number must be > 0", "directionIndex": i, "specializationIndex": j, "index": k})
					return
				}
				var semID string
				err := tx.QueryRow(ctx, `
					INSERT INTO semesters(specialization_id, number)
					VALUES($1, $2)
					ON CONFLICT (specialization_id, number) DO UPDATE SET updated_at = now()
					RETURNING id`, specID, se.Number).Scan(&semID)
				if err != nil {
					code, body := dbErr(err)
					writeJSON(w, code, body)
					return
				}

				for m, di := range se.Disciplines {
					if trim(di.Name) == "" {
						writeJSON(w, http.StatusBadRequest, map[string]any{"error": "discipline name is required", "directionIndex": i, "specializationIndex": j, "semesterIndex": k, "index": m})
						return
					}
					var discID string
					err := tx.QueryRow(ctx, `
						INSERT INTO disciplines(semester_id, name, annotation, description)
						VALUES($1, $2, $3, $4)
						ON CONFLICT (semester_id, name) DO UPDATE
						SET annotation = EXCLUDED.annotation, description = EXCLUDED.description, updated_at = now()
						RETURNING id`,
						semID, trim(di.Name), trim(di.Annotation), trim(di.Description)).Scan(&discID)
					if err != nil {
						code, body := dbErr(err)
						writeJSON(w, code, body)
						return
					}

					for n, c := range di.Competencies {
						if trim(c.Code) == "" {
							writeJSON(w, http.StatusBadRequest, map[string]any{"error": "competency code is required", "directionIndex": i, "specializationIndex": j, "semesterIndex": k, "disciplineIndex": m, "index": n})
							return
						}
						if c.CompetenceType < 0 || c.CompetenceType > 2 {
							writeJSON(w, http.StatusBadRequest, map[string]any{"error": "competenceType must be in [0,1,2]"})
							return
						}
						_, err := tx.Exec(ctx, `
							INSERT INTO competencies(discipline_id, code, competence_type, description, knowledge, skills, ownership)
							VALUES($1, $2, $3, $4, $5, $6, $7)
							ON CONFLICT (discipline_id, code) DO UPDATE
							SET competence_type = EXCLUDED.competence_type,
								description = EXCLUDED.description,
								knowledge = EXCLUDED.knowledge,
								skills = EXCLUDED.skills,
								ownership = EXCLUDED.ownership,
								updated_at = now()`,
							discID, trim(c.Code), c.CompetenceType, trim(c.Description), trim(c.Knowledge), trim(c.Skills), trim(c.Ownership))
						if err != nil {
							code, body := dbErr(err)
							writeJSON(w, code, body)
							return
						}
					}
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		code, body := dbErr(err)
		writeJSON(w, code, body)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "import completed"})
}

func (s *Server) listDirections(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name FROM directions ORDER BY name`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer rows.Close()
	var out []Direction
	for rows.Next() {
		var x Direction
		if err := rows.Scan(&x.ID, &x.Name); err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getDirection(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	var x Direction
	err = s.db.QueryRow(r.Context(), `SELECT id, name FROM directions WHERE id=$1`, id).Scan(&x.ID, &x.Name)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, x)
}

func (s *Server) createDirection(w http.ResponseWriter, r *http.Request) {
	var req Direction
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	req.Name = trim(req.Name)
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name is required"})
		return
	}
	err := s.db.QueryRow(r.Context(), `INSERT INTO directions(name) VALUES($1) RETURNING id`, req.Name).Scan(&req.ID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) updateDirection(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	var req Direction
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	req.Name = trim(req.Name)
	err = s.db.QueryRow(r.Context(), `UPDATE directions SET name=$1, updated_at=now() WHERE id=$2 RETURNING id, name`, req.Name, id).Scan(&req.ID, &req.Name)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) deleteDirection(w http.ResponseWriter, r *http.Request) {
	deleteByID(r.Context(), s.db, w, "directions", chi.URLParam(r, "id"))
}

func (s *Server) bulkUpsertDirections(w http.ResponseWriter, r *http.Request) {
	var req []Direction
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if len(req) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "empty payload"})
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer tx.Rollback(r.Context())

	out := make([]Direction, 0, len(req))
	for i, d := range req {
		if trim(d.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name is required", "index": i})
			return
		}
		var row Direction
		err := tx.QueryRow(r.Context(), `
			INSERT INTO directions(name)
			VALUES($1)
			ON CONFLICT (name) DO UPDATE SET updated_at = now()
			RETURNING id, name`, trim(d.Name)).Scan(&row.ID, &row.Name)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listSpecializations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, direction_id, name FROM specializations ORDER BY name`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer rows.Close()
	var out []Specialization
	for rows.Next() {
		var x Specialization
		if err := rows.Scan(&x.ID, &x.DirectionID, &x.Name); err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getSpecialization(w http.ResponseWriter, r *http.Request) {
	readOne(w, r, s.db, `SELECT id, direction_id, name FROM specializations WHERE id=$1`, func(row pgx.Row) (any, error) {
		var x Specialization
		err := row.Scan(&x.ID, &x.DirectionID, &x.Name)
		return x, err
	})
}

func (s *Server) createSpecialization(w http.ResponseWriter, r *http.Request) {
	var req Specialization
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if trim(req.Name) == "" || trim(req.DirectionID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "directionId and name are required"})
		return
	}
	err := s.db.QueryRow(r.Context(), `INSERT INTO specializations(direction_id, name) VALUES($1, $2) RETURNING id`, req.DirectionID, trim(req.Name)).Scan(&req.ID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	req.Name = trim(req.Name)
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) updateSpecialization(w http.ResponseWriter, r *http.Request) {
	updateByID(w, r, s.db,
		func(reqBody []byte, id uuid.UUID) (any, error) {
			var req Specialization
			if err := json.Unmarshal(reqBody, &req); err != nil {
				return nil, err
			}
			err := s.db.QueryRow(r.Context(),
				`UPDATE specializations SET direction_id=$1, name=$2, updated_at=now() WHERE id=$3 RETURNING id, direction_id, name`,
				req.DirectionID, trim(req.Name), id).Scan(&req.ID, &req.DirectionID, &req.Name)
			return req, err
		})
}

func (s *Server) deleteSpecialization(w http.ResponseWriter, r *http.Request) {
	deleteByID(r.Context(), s.db, w, "specializations", chi.URLParam(r, "id"))
}

func (s *Server) bulkUpsertSpecializations(w http.ResponseWriter, r *http.Request) {
	var req []Specialization
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var out []Specialization
	for i, x := range req {
		if trim(x.DirectionID) == "" || trim(x.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "directionId and name are required", "index": i})
			return
		}
		var row Specialization
		err := tx.QueryRow(r.Context(),
			`INSERT INTO specializations(direction_id, name) VALUES($1, $2)
			 ON CONFLICT (direction_id, name) DO UPDATE SET updated_at=now()
			 RETURNING id, direction_id, name`,
			x.DirectionID, trim(x.Name)).Scan(&row.ID, &row.DirectionID, &row.Name)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listSemesters(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, specialization_id, number FROM semesters ORDER BY number`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer rows.Close()
	var out []Semester
	for rows.Next() {
		var x Semester
		if err := rows.Scan(&x.ID, &x.SpecializationID, &x.Number); err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getSemester(w http.ResponseWriter, r *http.Request) {
	readOne(w, r, s.db, `SELECT id, specialization_id, number FROM semesters WHERE id=$1`, func(row pgx.Row) (any, error) {
		var x Semester
		err := row.Scan(&x.ID, &x.SpecializationID, &x.Number)
		return x, err
	})
}

func (s *Server) createSemester(w http.ResponseWriter, r *http.Request) {
	var req Semester
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Number <= 0 || trim(req.SpecializationID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "specializationId and positive number are required"})
		return
	}
	err := s.db.QueryRow(r.Context(), `INSERT INTO semesters(specialization_id, number) VALUES($1, $2) RETURNING id`, req.SpecializationID, req.Number).Scan(&req.ID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) updateSemester(w http.ResponseWriter, r *http.Request) {
	updateByID(w, r, s.db, func(reqBody []byte, id uuid.UUID) (any, error) {
		var req Semester
		if err := json.Unmarshal(reqBody, &req); err != nil {
			return nil, err
		}
		err := s.db.QueryRow(r.Context(),
			`UPDATE semesters SET specialization_id=$1, number=$2, updated_at=now() WHERE id=$3 RETURNING id, specialization_id, number`,
			req.SpecializationID, req.Number, id).Scan(&req.ID, &req.SpecializationID, &req.Number)
		return req, err
	})
}

func (s *Server) deleteSemester(w http.ResponseWriter, r *http.Request) {
	deleteByID(r.Context(), s.db, w, "semesters", chi.URLParam(r, "id"))
}

func (s *Server) bulkUpsertSemesters(w http.ResponseWriter, r *http.Request) {
	var req []Semester
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var out []Semester
	for i, x := range req {
		if x.Number <= 0 || trim(x.SpecializationID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "specializationId and positive number are required", "index": i})
			return
		}
		var row Semester
		err := tx.QueryRow(r.Context(),
			`INSERT INTO semesters(specialization_id, number) VALUES($1, $2)
			 ON CONFLICT (specialization_id, number) DO UPDATE SET updated_at=now()
			 RETURNING id, specialization_id, number`,
			x.SpecializationID, x.Number).Scan(&row.ID, &row.SpecializationID, &row.Number)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listDisciplines(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, semester_id, name, annotation, description FROM disciplines ORDER BY name`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer rows.Close()
	var out []Discipline
	for rows.Next() {
		var x Discipline
		if err := rows.Scan(&x.ID, &x.SemesterID, &x.Name, &x.Annotation, &x.Description); err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getDiscipline(w http.ResponseWriter, r *http.Request) {
	readOne(w, r, s.db, `SELECT id, semester_id, name, annotation, description FROM disciplines WHERE id=$1`, func(row pgx.Row) (any, error) {
		var x Discipline
		err := row.Scan(&x.ID, &x.SemesterID, &x.Name, &x.Annotation, &x.Description)
		return x, err
	})
}

func (s *Server) createDiscipline(w http.ResponseWriter, r *http.Request) {
	var req Discipline
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if trim(req.SemesterID) == "" || trim(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "semesterId and name are required"})
		return
	}
	err := s.db.QueryRow(r.Context(),
		`INSERT INTO disciplines(semester_id, name, annotation, description) VALUES($1, $2, $3, $4) RETURNING id`,
		req.SemesterID, trim(req.Name), trim(req.Annotation), trim(req.Description)).Scan(&req.ID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	req.Name = trim(req.Name)
	req.Annotation = trim(req.Annotation)
	req.Description = trim(req.Description)
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) updateDiscipline(w http.ResponseWriter, r *http.Request) {
	updateByID(w, r, s.db, func(reqBody []byte, id uuid.UUID) (any, error) {
		var req Discipline
		if err := json.Unmarshal(reqBody, &req); err != nil {
			return nil, err
		}
		err := s.db.QueryRow(r.Context(),
			`UPDATE disciplines SET semester_id=$1, name=$2, annotation=$3, description=$4, updated_at=now() WHERE id=$5
			 RETURNING id, semester_id, name, annotation, description`,
			req.SemesterID, trim(req.Name), trim(req.Annotation), trim(req.Description), id).
			Scan(&req.ID, &req.SemesterID, &req.Name, &req.Annotation, &req.Description)
		return req, err
	})
}

func (s *Server) deleteDiscipline(w http.ResponseWriter, r *http.Request) {
	deleteByID(r.Context(), s.db, w, "disciplines", chi.URLParam(r, "id"))
}

func (s *Server) bulkUpsertDisciplines(w http.ResponseWriter, r *http.Request) {
	var req []Discipline
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var out []Discipline
	for i, x := range req {
		if trim(x.SemesterID) == "" || trim(x.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "semesterId and name are required", "index": i})
			return
		}
		var row Discipline
		err := tx.QueryRow(r.Context(),
			`INSERT INTO disciplines(semester_id, name, annotation, description) VALUES($1, $2, $3, $4)
			 ON CONFLICT (semester_id, name) DO UPDATE
			 SET annotation=EXCLUDED.annotation, description=EXCLUDED.description, updated_at=now()
			 RETURNING id, semester_id, name, annotation, description`,
			x.SemesterID, trim(x.Name), trim(x.Annotation), trim(x.Description)).
			Scan(&row.ID, &row.SemesterID, &row.Name, &row.Annotation, &row.Description)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listCompetencies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, discipline_id, code, competence_type, description, knowledge, skills, ownership FROM competencies ORDER BY code`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer rows.Close()
	var out []Competency
	for rows.Next() {
		var x Competency
		if err := rows.Scan(&x.ID, &x.DisciplineID, &x.Code, &x.CompetenceType, &x.Description, &x.Knowledge, &x.Skills, &x.Ownership); err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getCompetency(w http.ResponseWriter, r *http.Request) {
	readOne(w, r, s.db, `SELECT id, discipline_id, code, competence_type, description, knowledge, skills, ownership FROM competencies WHERE id=$1`, func(row pgx.Row) (any, error) {
		var x Competency
		err := row.Scan(&x.ID, &x.DisciplineID, &x.Code, &x.CompetenceType, &x.Description, &x.Knowledge, &x.Skills, &x.Ownership)
		return x, err
	})
}

func (s *Server) createCompetency(w http.ResponseWriter, r *http.Request) {
	var req Competency
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if trim(req.DisciplineID) == "" || trim(req.Code) == "" || req.CompetenceType < 0 || req.CompetenceType > 2 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "disciplineId, code and competenceType in [0,1,2] are required"})
		return
	}
	err := s.db.QueryRow(r.Context(), `
		INSERT INTO competencies(discipline_id, code, competence_type, description, knowledge, skills, ownership)
		VALUES($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		req.DisciplineID, trim(req.Code), req.CompetenceType, trim(req.Description), trim(req.Knowledge), trim(req.Skills), trim(req.Ownership)).
		Scan(&req.ID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	req.Code = trim(req.Code)
	req.Description = trim(req.Description)
	req.Knowledge = trim(req.Knowledge)
	req.Skills = trim(req.Skills)
	req.Ownership = trim(req.Ownership)
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) updateCompetency(w http.ResponseWriter, r *http.Request) {
	updateByID(w, r, s.db, func(reqBody []byte, id uuid.UUID) (any, error) {
		var req Competency
		if err := json.Unmarshal(reqBody, &req); err != nil {
			return nil, err
		}
		err := s.db.QueryRow(r.Context(), `
			UPDATE competencies SET discipline_id=$1, code=$2, competence_type=$3, description=$4, knowledge=$5, skills=$6, ownership=$7, updated_at=now()
			WHERE id=$8
			RETURNING id, discipline_id, code, competence_type, description, knowledge, skills, ownership`,
			req.DisciplineID, trim(req.Code), req.CompetenceType, trim(req.Description), trim(req.Knowledge), trim(req.Skills), trim(req.Ownership), id).
			Scan(&req.ID, &req.DisciplineID, &req.Code, &req.CompetenceType, &req.Description, &req.Knowledge, &req.Skills, &req.Ownership)
		return req, err
	})
}

func (s *Server) deleteCompetency(w http.ResponseWriter, r *http.Request) {
	deleteByID(r.Context(), s.db, w, "competencies", chi.URLParam(r, "id"))
}

func (s *Server) bulkUpsertCompetencies(w http.ResponseWriter, r *http.Request) {
	var req []Competency
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var out []Competency
	for i, x := range req {
		if trim(x.DisciplineID) == "" || trim(x.Code) == "" || x.CompetenceType < 0 || x.CompetenceType > 2 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "disciplineId, code and competenceType in [0,1,2] are required", "index": i})
			return
		}
		var row Competency
		err := tx.QueryRow(r.Context(), `
			INSERT INTO competencies(discipline_id, code, competence_type, description, knowledge, skills, ownership)
			VALUES($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (discipline_id, code) DO UPDATE
			SET competence_type=EXCLUDED.competence_type, description=EXCLUDED.description, knowledge=EXCLUDED.knowledge, skills=EXCLUDED.skills, ownership=EXCLUDED.ownership, updated_at=now()
			RETURNING id, discipline_id, code, competence_type, description, knowledge, skills, ownership`,
			x.DisciplineID, trim(x.Code), x.CompetenceType, trim(x.Description), trim(x.Knowledge), trim(x.Skills), trim(x.Ownership)).
			Scan(&row.ID, &row.DisciplineID, &row.Code, &row.CompetenceType, &row.Description, &row.Knowledge, &row.Skills, &row.Ownership)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		out = append(out, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func writeDBErr(w http.ResponseWriter, err error) {
	code, payload := dbErr(err)
	writeJSON(w, code, payload)
}

func readOne(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool, query string, scan func(row pgx.Row) (any, error)) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	result, err := scan(db.QueryRow(r.Context(), query, id))
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func deleteByID(ctx context.Context, db *pgxpool.Pool, w http.ResponseWriter, table, rawID string) {
	id, err := parseUUID(rawID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	cmd, err := db.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id=$1`, table), id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	if cmd.RowsAffected() == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func updateByID(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool, fn func(reqBody []byte, id uuid.UUID) (any, error)) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	var raw json.RawMessage
	if err := readJSON(r, &raw); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	result, err := fn(raw, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}
