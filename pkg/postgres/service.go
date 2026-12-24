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
	Delete(model interface{}, conds ...interface{}) error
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
	return this.db.Create(objects).Error
}

// Upsert inserts objects, updating all non-key columns on conflict;
// conflictColumns defaults to the primary key. Structs only, not maps.
func (this service) Upsert(objects interface{}, conflictColumns ...string) error {
	onConflict := clause.OnConflict{UpdateAll: true}
	for _, col := range conflictColumns {
		onConflict.Columns = append(onConflict.Columns, clause.Column{Name: col})
	}

	return this.db.Clauses(onConflict).Create(objects).Error
}

// Delete requires at least one condition; gorm refuses an unscoped delete.
func (this service) Delete(model interface{}, conds ...interface{}) error {
	return this.db.Delete(model, conds...).Error
}

func (this service) GetOrCreate(result, conditions interface{}) error {
	err := this.db.FirstOrCreate(result, conditions).Error
	if err != nil {
		this.logger.Error(
			"GetOrCreate",
			"error", errorKind(err),
		)

		return err
	}

	return nil
}

func (this service) Find(model interface{}, conds ...interface{}) error {
	return this.db.Find(model, conds...).Error
}

// First loads the single matching row, returning ErrNotFound when there is none.
func (this service) First(model interface{}, conds ...interface{}) error {
	return this.db.First(model, conds...).Error
}

// Page loads an ordered, bounded slice. order is interpolated into ORDER BY, so
// it must be a literal owned by the caller — never a value derived from a request.
func (this service) Page(models interface{}, order string, limit int, conds ...interface{}) error {
	return this.db.Order(order).Limit(limit).Find(models, conds...).Error
}

// Transaction runs fn atomically; use fn's tx-bound Service inside the
// callback. Nested calls run in savepoints (mongo forbids nesting).
func (this service) Transaction(fn func(tx Service) error) error {
	return this.db.Transaction(func(txDB *gorm.DB) error {
		return fn(&service{logger: this.logger, db: txDB})
	})
}

func (this service) RunMigrations(models []interface{}) {
	if err := this.db.AutoMigrate(models...); err != nil {
		this.logger.Fatal(
			"running migration",
			"error", errorKind(err),
		)
	}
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
