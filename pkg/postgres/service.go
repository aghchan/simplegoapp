package postgres

import (
	"github.com/aghchan/simplegoapp/pkg/logger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	gormlogger "gorm.io/gorm/logger"
)

// ErrNotFound is returned by First when no row matches. Re-exported so callers
// never import gorm to test for it.
var ErrNotFound = gorm.ErrRecordNotFound

type Service interface {
	RunMigrations(models []interface{})

	Find(model interface{}, conds ...interface{}) error
	First(model interface{}, conds ...interface{}) error
	Page(models interface{}, order string, limit int, conds ...interface{}) error
	GetOrCreate(result, object interface{}) error
	Insert(objects interface{}) error
	Upsert(objects interface{}, conflictColumns ...string) error
	// Update sets columns of the rows conds match and returns how many changed.
	Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error)
	Delete(model interface{}, conds ...interface{}) error
	// DeleteReturning deletes the rows conds match, fills rows, a pointer to an
	// empty slice, with them, and returns how many there were.
	DeleteReturning(rows interface{}, conds ...interface{}) (int64, error)
	Transaction(fn func(tx Service) error) error
}

func NewService(
	config map[string]interface{},
	logger logger.Logger,
) Service {
	service := &service{
		logger: logger,
		db:     connect(logger, config),
	}

	return service
}

type service struct {
	logger logger.Logger

	db *gorm.DB
}

func (this service) Insert(objects interface{}) error {
	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.Create(objects)
	})
}

// Upsert inserts objects, updating all non-key columns on conflict;
// conflictColumns defaults to the primary key. Structs only, not maps.
func (this service) Upsert(objects interface{}, conflictColumns ...string) error {
	onConflict := clause.OnConflict{UpdateAll: true}
	for _, col := range conflictColumns {
		onConflict.Columns = append(onConflict.Columns, clause.Column{Name: col})
	}

	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.Clauses(onConflict).Create(objects)
	})
}

// Update requires at least one condition, as Delete does, and never inserts.
// model is a zero one: gorm adds a key it holds to the conditions.
func (this service) Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error) {
	conds, err := this.checkConds(model, conds)
	if err != nil {
		return 0, err
	}
	// gorm would still set an UpdatedAt column, and count the row as changed
	if len(values) == 0 {
		return 0, nil
	}

	return this.runCount(func(db *gorm.DB) *gorm.DB {
		db = db.Model(model)
		if len(conds) > 0 {
			db = db.Where(conds[0], conds[1:]...)
		}

		return db.Updates(values)
	})
}

// Delete requires at least one condition; gorm refuses an unscoped delete.
func (this service) Delete(model interface{}, conds ...interface{}) error {
	conds, err := this.checkConds(model, conds)
	if err != nil {
		return err
	}

	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.Delete(model, conds...)
	})
}

// DeleteReturning is one statement, so only one of concurrent calls gets a given row.
// It requires at least one condition, as Delete does.
func (this service) DeleteReturning(rows interface{}, conds ...interface{}) (int64, error) {
	conds, err := this.checkConds(rows, conds)
	if err != nil {
		return 0, err
	}

	return this.runCount(func(db *gorm.DB) *gorm.DB {
		return db.Clauses(clause.Returning{}).Delete(rows, conds...)
	})
}

// GetOrCreate loads the row that matches conditions into result, a pointer to a
// struct, inserting one when there is none.
func (this service) GetOrCreate(result, conditions interface{}) error {
	// Returned before the line below: a refusal is the caller's to see, and is
	// not logged.
	if err := this.checkCreate(result, conditions); err != nil {
		return err
	}

	// Not through run: the line below carries the kind of every failure, so
	// run's own would repeat it. A failed statement also has the query log's.
	err := this.db.FirstOrCreate(result, conditions).Error
	if err != nil {
		this.logger.Error(
			"GetOrCreate",
			"error", errorKind(err),
		)

		return wrap(err)
	}

	return nil
}

func (this service) Find(model interface{}, conds ...interface{}) error {
	conds, err := this.checkConds(model, conds)
	if err != nil {
		return err
	}

	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.Find(model, conds...)
	})
}

// First loads the single matching row, returning ErrNotFound when there is none.
func (this service) First(model interface{}, conds ...interface{}) error {
	conds, err := this.checkConds(model, conds)
	if err != nil {
		return err
	}

	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.First(model, conds...)
	})
}

// Page loads an ordered, bounded slice. order is interpolated into ORDER BY, so
// it must be a literal owned by the caller — never a value derived from a request.
func (this service) Page(models interface{}, order string, limit int, conds ...interface{}) error {
	conds, err := this.checkConds(models, conds)
	if err != nil {
		return err
	}

	return this.run(func(db *gorm.DB) *gorm.DB {
		return db.Order(order).Limit(limit).Find(models, conds...)
	})
}

// Transaction runs fn atomically; use fn's tx-bound Service inside the
// callback. Nested calls run in savepoints (mongo forbids nesting).
func (this service) Transaction(fn func(tx Service) error) error {
	var fnErr error
	err := this.db.Transaction(func(txDB *gorm.DB) error {
		fnErr = fn(&service{logger: this.logger, db: txDB})

		return fnErr
	})
	if err == nil {
		return nil
	}
	// The callback's error is the caller's own: they compare it with == and
	// wrote its text, so it is neither wrapped nor logged.
	if fnErr != nil {
		return err
	}

	// What is left is a failed begin or commit, which ran no statement and so
	// reached no log line.
	this.logCallFailed(err)

	return wrap(err)
}

func (this service) RunMigrations(models []interface{}) {
	if err := this.db.AutoMigrate(models...); err != nil {
		this.logger.Fatal(
			"running migration",
			"error", errorKind(err),
		)
	}
}

// run is the one place a method's gorm call ends, so none can return the
// driver's error unwrapped, or fail with no line in the log.
func (this service) run(call func(db *gorm.DB) *gorm.DB) error {
	// A fresh mark per call: one kept on the service or its db would let one
	// call's failed statement silence the next call's line.
	ctx, logged := withMark(this.db.Statement.Context)
	err := call(this.db.WithContext(ctx)).Error
	// gorm does not say whether it ran a statement, so the mark does
	if err != nil && err != ErrNotFound && !*logged {
		this.logCallFailed(err)
	}

	return wrap(err)
}

// runCount is run for a call whose row count the caller gets. A failed one
// counts 0: gorm keeps the statement's count when the commit after it fails.
func (this service) runCount(call func(db *gorm.DB) *gorm.DB) (int64, error) {
	var count int64
	err := this.run(func(db *gorm.DB) *gorm.DB {
		result := call(db)
		count = result.RowsAffected

		return result
	})
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (this service) logCallFailed(err error) {
	this.logger.Error(
		"postgres call failed",
		"error", errorKind(err),
	)
}

// gormConfig also sets two process-wide gorm variables, which gorm reads in
// place of the connection's logger: the recorder filter, which Scan asks for
// the values, and the default logger, which the schema parser writes to.
func gormConfig(logger logger.Logger) *gorm.Config {
	log := newQueryLog(logger)
	gormlogger.RecorderParamsFilter = dropParams
	gormlogger.Default = log

	return &gorm.Config{Logger: log}
}

var open = func(dsn string, logger logger.Logger) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(dsn), gormConfig(logger))
}

func connect(logger logger.Logger, config map[string]interface{}) *gorm.DB {
	dsn, err := dsn(config)
	if err != nil {
		panic(err)
	}

	db, err := open(dsn, logger)
	if err != nil {
		logger.Fatal(
			"connecting to postgres",
			"error", redact(err.Error(), dsn, config["postgres_password"].(string)),
		)
	}

	return db
}
