package web

import (
	"net/http"
	"sort"
	"strconv"

	"controle-gastos/internal/app"
	"controle-gastos/internal/finance"
)

// tabCategories is the profile tab that manages the categories.
const tabCategories = "categorias"

// categoriesData loads the categories tab: every category with its use.
func (s *Server) categoriesData(r *http.Request, data page) error {
	cats, err := svcOf(r).CategoryList("")
	if err != nil {
		return err
	}
	var inc, exp []app.CategoryInfo
	for _, c := range cats {
		if c.Kind == finance.Income {
			inc = append(inc, c)
		} else {
			exp = append(exp, c)
		}
	}
	data["IncomeCats"], data["ExpenseCats"] = inc, exp
	return nil
}

func (s *Server) renameCategory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	c, err := svcOf(r).RenameCategory(id, r.FormValue("name"))
	if err != nil {
		s.fail(w, err)
		return
	}
	profileDone(w, r, tabCategories, "Categoria renomeada para "+c.Name)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	res, err := svcOf(r).DeleteCategory(id, app.CategoryRef{ID: formID(r, "into")})
	if err != nil {
		s.fail(w, err)
		return
	}
	msg := "Categoria " + res.Deleted.Name + " excluída"
	if res.Into.ID != 0 && res.Moved.InUse() {
		msg += "; " + app.UseText(res.Moved) + " foram para " + res.Into.Name
	}
	profileDone(w, r, tabCategories, msg)
}

// categoryBudget sets whether one category counts in the budget (Categorias tab).
func (s *Server) categoryBudget(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	c, err := svcOf(r).SetCategoryInBudget(id, r.FormValue("in_budget") != "")
	if err != nil {
		s.fail(w, err)
		return
	}
	msg := c.Name + " conta no orçamento"
	if !c.InBudget {
		msg = c.Name + " fica fora do orçamento"
	}
	profileDone(w, r, tabCategories, msg)
}

// budgetCategories saves the home page's checklist: the checked categories
// count in the budget, the others stay out.
func (s *Server) budgetCategories(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		badRequest(w, "formulário inválido")
		return
	}
	var ids []int64
	for _, v := range r.PostForm["in"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			badRequest(w, "categoria inválida")
			return
		}
		ids = append(ids, id)
	}
	if err := svcOf(r).SetBudgetCategories(ids); err != nil {
		s.fail(w, err)
		return
	}
	to := "/#orc-how"
	if m, err := finance.ParseMonth(r.FormValue("orcamento")); err == nil { // stay on the month on screen
		to = "/?orcamento=" + m.String() + "#orc-how"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// budgetRow is one expense category in the home page's "how it's computed".
type budgetRow struct {
	ID       int64
	Name     string
	Amount   int64
	InBudget bool
}

// budgetRows lists every expense category with its purchases this month
// (largest first, then the ones without purchases by name).
func budgetRows(cats []app.CategoryInfo, bd finance.BudgetBreakdown) []budgetRow {
	byName := map[string]int64{}
	for _, p := range bd.Parts {
		byName[p.Category] += p.Amount
	}
	out := make([]budgetRow, len(cats))
	for i, c := range cats { // cats come sorted by name
		out[i] = budgetRow{ID: c.ID, Name: c.Name, Amount: byName[c.Name], InBudget: c.InBudget}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
	return out
}
