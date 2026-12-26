package postgrestest

import (
	"sync"

	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// Call is one call of a Service method, as a hook sees it. Conds holds the
// conditions, for GetOrCreate its one; Transaction has neither.
type Call struct {
	Method string
	Model  interface{}
	Conds  []interface{}
}

// Hooked passes every call on to the service it wraps, after its hook. The
// calls made on a Transaction's own Service are hooked and counted too;
// RunMigrations is not.
type Hooked struct {
	postgres.Service

	state *hookState
}

type hookState struct {
	mutex   sync.Mutex
	hook    func(Call) error
	calls   map[string]int
	changed map[string]int64
}

func Hook(svc postgres.Service) *Hooked {
	return &Hooked{Service: svc, state: &hookState{calls: map[string]int{}, changed: map[string]int64{}}}
}

// Before sets the hook, which runs before each call; nil clears it. An error it
// returns is returned in place of the call. It may block: calls do not wait for
// each other.
func (this *Hooked) Before(hook func(Call) error) {
	this.state.mutex.Lock()
	defer this.state.mutex.Unlock()

	this.state.hook = hook
}

// Calls counts the calls of method since the last Reset, those the hook failed
// or still blocks included; "" counts every method's.
func (this *Hooked) Calls(method string) int {
	this.state.mutex.Lock()
	defer this.state.mutex.Unlock()

	if method != "" {
		return this.state.calls[method]
	}

	total := 0
	for _, count := range this.state.calls {
		total += count
	}

	return total
}

// Changed is the sum of the row counts method, "Update" or "DeleteReturning",
// has returned since the last Reset.
func (this *Hooked) Changed(method string) int64 {
	this.state.mutex.Lock()
	defer this.state.mutex.Unlock()

	return this.state.changed[method]
}

// Reset zeroes the counts and leaves the hook set.
func (this *Hooked) Reset() {
	this.state.mutex.Lock()
	defer this.state.mutex.Unlock()

	this.state.calls = map[string]int{}
	this.state.changed = map[string]int64{}
}

func (this *Hooked) Find(model interface{}, conds ...interface{}) error {
	if err := this.before(Call{Method: "Find", Model: model, Conds: conds}); err != nil {
		return err
	}

	return this.Service.Find(model, conds...)
}

func (this *Hooked) First(model interface{}, conds ...interface{}) error {
	if err := this.before(Call{Method: "First", Model: model, Conds: conds}); err != nil {
		return err
	}

	return this.Service.First(model, conds...)
}

func (this *Hooked) Page(models interface{}, order string, limit int, conds ...interface{}) error {
	if err := this.before(Call{Method: "Page", Model: models, Conds: conds}); err != nil {
		return err
	}

	return this.Service.Page(models, order, limit, conds...)
}

func (this *Hooked) GetOrCreate(result, object interface{}) error {
	if err := this.before(Call{Method: "GetOrCreate", Model: result, Conds: []interface{}{object}}); err != nil {
		return err
	}

	return this.Service.GetOrCreate(result, object)
}

func (this *Hooked) Insert(objects interface{}) error {
	if err := this.before(Call{Method: "Insert", Model: objects}); err != nil {
		return err
	}

	return this.Service.Insert(objects)
}

func (this *Hooked) Upsert(objects interface{}, conflictColumns ...string) error {
	if err := this.before(Call{Method: "Upsert", Model: objects}); err != nil {
		return err
	}

	return this.Service.Upsert(objects, conflictColumns...)
}

func (this *Hooked) Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error) {
	if err := this.before(Call{Method: "Update", Model: model, Conds: conds}); err != nil {
		return 0, err
	}

	count, err := this.Service.Update(model, values, conds...)
	this.addChanged("Update", count)

	return count, err
}

func (this *Hooked) Delete(model interface{}, conds ...interface{}) error {
	if err := this.before(Call{Method: "Delete", Model: model, Conds: conds}); err != nil {
		return err
	}

	return this.Service.Delete(model, conds...)
}

func (this *Hooked) DeleteReturning(rows interface{}, conds ...interface{}) (int64, error) {
	if err := this.before(Call{Method: "DeleteReturning", Model: rows, Conds: conds}); err != nil {
		return 0, err
	}

	count, err := this.Service.DeleteReturning(rows, conds...)
	this.addChanged("DeleteReturning", count)

	return count, err
}

func (this *Hooked) Transaction(fn func(tx postgres.Service) error) error {
	if err := this.before(Call{Method: "Transaction"}); err != nil {
		return err
	}

	return this.Service.Transaction(func(tx postgres.Service) error {
		return fn(&Hooked{Service: tx, state: this.state})
	})
}

func (this *Hooked) before(call Call) error {
	this.state.mutex.Lock()
	this.state.calls[call.Method]++
	hook := this.state.hook
	this.state.mutex.Unlock()

	// outside the mutex, so that a hook that blocks holds up only its own call
	if hook == nil {
		return nil
	}

	return hook(call)
}

func (this *Hooked) addChanged(method string, count int64) {
	this.state.mutex.Lock()
	defer this.state.mutex.Unlock()

	this.state.changed[method] += count
}
