package openrouter

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
)

// Mock replies for the plan request types. The strategies render a machine-readable
// "KEY: value" constraints block (REQUEST_TYPE, TRAINING_DAYS_REQUIRED, DAY_OF_WEEK,
// MEAL_SLOT_TYPES, CURRENT_NAME, ...) into the user prompt and into the repair schema;
// the mock reads it back so that its canned replies honour the request's shape.

var constraintLineRegex = regexp.MustCompile(`(?m)^([A-Z_]+):[ \t]*(.*?)[ \t]*$`)

// mockConstraints extracts the first occurrence of every "KEY: value" line from text.
func mockConstraints(text string) map[string]string {
	out := make(map[string]string)
	for _, m := range constraintLineRegex.FindAllStringSubmatch(text, -1) {
		if _, seen := out[m[1]]; !seen {
			out[m[1]] = m[2]
		}
	}
	return out
}

// mockPlanReply returns a canned reply for a plan request type, or ok=false when the
// text does not carry a plan constraints block.
func mockPlanReply(text string) (reply string, ok bool) {
	c := mockConstraints(text)

	var data interface{}
	switch domain.RequestType(c["REQUEST_TYPE"]) {
	case domain.RequestTypeWeeklyRoutine:
		data = mockWeeklyRoutine(c)
	case domain.RequestTypeDietDay:
		data = mockDietDay(c)
	case domain.RequestTypeExerciseAlternative:
		data = mockExerciseAlternative(c)
	case domain.RequestTypeRecipeAlternative:
		data = mockRecipeAlternative(c)
	default:
		return "", false
	}

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
func stringPtr(v string) *string  { return &v }
func atoiOr(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return def
}

// --- Weekly routine ---

// trainingDayPatterns spreads N training days over the week (0 = Monday).
var trainingDayPatterns = map[int][]int{
	1: {0},
	2: {0, 3},
	3: {0, 2, 4},
	4: {0, 1, 3, 4},
	5: {0, 1, 2, 3, 4},
	6: {0, 1, 2, 3, 4, 5},
	7: {0, 1, 2, 3, 4, 5, 6},
}

var mockSessions = []struct {
	title     string
	exercises []domain.Exercise
}{
	{"Tren superior", []domain.Exercise{
		{Name: "Press de banca con mancuernas", MuscleGroup: "Pecho", Sets: 4, Reps: intPtr(10), RestSeconds: 90, SuggestedWeightKg: floatPtr(12.5), Instructions: "Baja las mancuernas hasta la altura del pecho y empuja sin bloquear los codos."},
		{Name: "Remo con mancuerna a una mano", MuscleGroup: "Espalda", Sets: 3, Reps: intPtr(12), RestSeconds: 75, SuggestedWeightKg: floatPtr(14), Instructions: "Apoya una rodilla en el banco y lleva la mancuerna hacia la cadera con la espalda recta."},
		{Name: "Plancha frontal", MuscleGroup: "Abdomen", Sets: 3, DurationSeconds: intPtr(40), RestSeconds: 45, Instructions: "Mantén el cuerpo en línea recta apretando abdomen y glúteos."},
	}},
	{"Tren inferior", []domain.Exercise{
		{Name: "Sentadilla goblet", MuscleGroup: "Piernas", Sets: 4, Reps: intPtr(12), RestSeconds: 90, SuggestedWeightKg: floatPtr(16), Instructions: "Sostén la mancuerna frente al pecho y baja con la espalda recta hasta que los muslos queden paralelos al piso."},
		{Name: "Peso muerto rumano con mancuernas", MuscleGroup: "Isquiotibiales", Sets: 3, Reps: intPtr(10), RestSeconds: 90, SuggestedWeightKg: floatPtr(14), Instructions: "Lleva la cadera hacia atrás con las rodillas semiflexionadas y baja las mancuernas pegadas a las piernas."},
		{Name: "Puente de glúteo", MuscleGroup: "Glúteos", Sets: 3, Reps: intPtr(15), RestSeconds: 60, Instructions: "Empuja con los talones y eleva la cadera hasta alinear rodillas, cadera y hombros."},
	}},
	{"Cuerpo completo", []domain.Exercise{
		{Name: "Zancadas alternas", MuscleGroup: "Piernas", Sets: 3, Reps: intPtr(10), RestSeconds: 75, Instructions: "Da un paso largo y baja hasta que ambas rodillas formen 90 grados, alternando piernas."},
		{Name: "Flexiones de brazos inclinadas", MuscleGroup: "Pecho", Sets: 3, Reps: intPtr(12), RestSeconds: 60, Instructions: "Apoya las manos en el banco y baja el pecho controlando el movimiento."},
		{Name: "Escaladores", MuscleGroup: "Abdomen", Sets: 3, DurationSeconds: intPtr(30), RestSeconds: 45, Instructions: "En posición de plancha lleva las rodillas al pecho de forma alterna y rápida."},
	}},
}

func mockWeeklyRoutine(c map[string]string) domain.WeeklyRoutine {
	n := atoiOr(c["TRAINING_DAYS_REQUIRED"], 3)
	if n < 1 || n > 7 {
		n = 3
	}
	training := make(map[int]bool)
	for _, idx := range trainingDayPatterns[n] {
		training[idx] = true
	}

	routine := domain.WeeklyRoutine{Days: make([]domain.RoutineDay, 0, len(domain.DaysOfWeek))}
	session := 0
	for i, day := range domain.DaysOfWeek {
		if !training[i] {
			routine.Days = append(routine.Days, domain.RoutineDay{DayOfWeek: day, Type: domain.DayTypeRest, Exercises: []domain.Exercise{}})
			continue
		}
		s := mockSessions[session%len(mockSessions)]
		session++
		routine.Days = append(routine.Days, domain.RoutineDay{
			DayOfWeek: day,
			Type:      domain.DayTypeTraining,
			Title:     stringPtr(s.title),
			Exercises: s.exercises,
		})
	}
	return routine
}

// --- Diet day and recipes ---

var mockRecipesByMeal = map[string][]domain.Recipe{
	"BREAKFAST": {
		{Name: "Arepa con huevo y aguacate", Ingredients: []domain.Ingredient{{Name: "Arepa de maíz", Amount: 80, Unit: "G"}, {Name: "Huevo", Amount: 100, Unit: "G"}, {Name: "Aguacate", Amount: 50, Unit: "G"}}, Steps: []string{"Asa la arepa 4 minutos por lado.", "Prepara los huevos revueltos en una sartén antiadherente.", "Sirve la arepa con los huevos y el aguacate en tajadas."}, PrepMinutes: 15, PerServing: domain.Nutrition{Kcal: 520, ProteinG: 22, CarbsG: 45, FatG: 27}},
		{Name: "Calentado de fríjoles con huevo", Ingredients: []domain.Ingredient{{Name: "Fríjoles cocidos", Amount: 150, Unit: "G"}, {Name: "Arroz cocido", Amount: 100, Unit: "G"}, {Name: "Huevo", Amount: 50, Unit: "G"}}, Steps: []string{"Calienta los fríjoles con el arroz en una sartén.", "Fríe el huevo con poco aceite y sírvelo encima."}, PrepMinutes: 15, PerServing: domain.Nutrition{Kcal: 480, ProteinG: 21, CarbsG: 68, FatG: 12}},
		{Name: "Avena en hojuelas con banano", Ingredients: []domain.Ingredient{{Name: "Avena en hojuelas", Amount: 60, Unit: "G"}, {Name: "Leche deslactosada", Amount: 250, Unit: "ML"}, {Name: "Banano", Amount: 100, Unit: "G"}}, Steps: []string{"Cocina la avena con la leche a fuego medio por 5 minutos.", "Sirve con el banano en rodajas."}, PrepMinutes: 10, PerServing: domain.Nutrition{Kcal: 430, ProteinG: 16, CarbsG: 72, FatG: 9}},
	},
	"LUNCH": {
		{Name: "Pechuga a la plancha con arroz y ensalada", Ingredients: []domain.Ingredient{{Name: "Pechuga de pollo", Amount: 150, Unit: "G"}, {Name: "Arroz blanco cocido", Amount: 150, Unit: "G"}, {Name: "Tomate y lechuga", Amount: 120, Unit: "G"}, {Name: "Aceite de oliva", Amount: 10, Unit: "ML"}}, Steps: []string{"Sazona la pechuga con sal, ajo y comino.", "Ásala en la plancha 6 minutos por lado.", "Sirve con el arroz y la ensalada aliñada con el aceite."}, PrepMinutes: 30, PerServing: domain.Nutrition{Kcal: 650, ProteinG: 50, CarbsG: 62, FatG: 18}},
		{Name: "Lentejas con arroz y plátano maduro", Ingredients: []domain.Ingredient{{Name: "Lentejas cocidas", Amount: 200, Unit: "G"}, {Name: "Arroz blanco cocido", Amount: 120, Unit: "G"}, {Name: "Plátano maduro", Amount: 80, Unit: "G"}}, Steps: []string{"Calienta las lentejas con hogao.", "Asa el plátano maduro en tajadas.", "Sirve con el arroz."}, PrepMinutes: 35, PerServing: domain.Nutrition{Kcal: 620, ProteinG: 26, CarbsG: 110, FatG: 6}},
	},
	"DINNER": {
		{Name: "Tilapia al horno con papa criolla", Ingredients: []domain.Ingredient{{Name: "Filete de tilapia", Amount: 150, Unit: "G"}, {Name: "Papa criolla", Amount: 200, Unit: "G"}, {Name: "Brócoli", Amount: 100, Unit: "G"}}, Steps: []string{"Hornea la tilapia sazonada con limón a 200 °C por 15 minutos.", "Cocina la papa criolla y el brócoli al vapor.", "Sirve todo junto."}, PrepMinutes: 30, PerServing: domain.Nutrition{Kcal: 480, ProteinG: 38, CarbsG: 48, FatG: 10}},
		{Name: "Omelette de espinaca con queso campesino", Ingredients: []domain.Ingredient{{Name: "Huevo", Amount: 150, Unit: "G"}, {Name: "Espinaca", Amount: 60, Unit: "G"}, {Name: "Queso campesino", Amount: 40, Unit: "G"}}, Steps: []string{"Bate los huevos con la espinaca picada.", "Cocina en sartén antiadherente y agrega el queso antes de doblar."}, PrepMinutes: 15, PerServing: domain.Nutrition{Kcal: 420, ProteinG: 30, CarbsG: 4, FatG: 30}},
	},
	"SNACK": {
		{Name: "Yogur griego con mango", Ingredients: []domain.Ingredient{{Name: "Yogur griego natural", Amount: 170, Unit: "G"}, {Name: "Mango", Amount: 100, Unit: "G"}}, Steps: []string{"Pica el mango en cubos y mézclalo con el yogur."}, PrepMinutes: 5, PerServing: domain.Nutrition{Kcal: 220, ProteinG: 16, CarbsG: 25, FatG: 6}},
		{Name: "Guayaba con queso campesino", Ingredients: []domain.Ingredient{{Name: "Guayaba", Amount: 150, Unit: "G"}, {Name: "Queso campesino", Amount: 40, Unit: "G"}}, Steps: []string{"Lava y parte la guayaba en tajadas.", "Sírvela con el queso en cubos."}, PrepMinutes: 5, PerServing: domain.Nutrition{Kcal: 210, ProteinG: 10, CarbsG: 22, FatG: 9}},
	},
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// pickRecipe returns the n-th canned recipe for a meal type whose name differs from avoid.
func pickRecipe(mealType string, n int, avoid string) domain.Recipe {
	pool, ok := mockRecipesByMeal[mealType]
	if !ok {
		pool = mockRecipesByMeal["LUNCH"]
	}
	for i := 0; i < len(pool); i++ {
		r := pool[(n+i)%len(pool)]
		if !strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(avoid)) {
			return r
		}
	}
	return pool[0]
}

// withTargetKcal sets the per-serving energy to the slot target when one is given.
func withTargetKcal(r domain.Recipe, target int) domain.Recipe {
	if target > 0 {
		r.PerServing.Kcal = target
	}
	return r
}

func mockDietDay(c map[string]string) domain.DietDay {
	day := c["DAY_OF_WEEK"]
	if !domain.IsOneOf(day, domain.DaysOfWeek) {
		day = "MONDAY"
	}
	types := splitList(c["MEAL_SLOT_TYPES"])
	if len(types) == 0 {
		types = []string{"BREAKFAST", "LUNCH", "DINNER"}
	}
	targets := splitList(c["MEAL_SLOT_TARGET_KCAL"])

	used := make(map[string]int)
	diet := domain.DietDay{DayOfWeek: day, Meals: make([]domain.Meal, 0, len(types))}
	for i, t := range types {
		target := 0
		if i < len(targets) {
			target = atoiOr(targets[i], 0)
		}
		recipe := withTargetKcal(pickRecipe(t, used[t], ""), target)
		used[t]++
		diet.Meals = append(diet.Meals, domain.Meal{Type: t, Recipe: recipe})
	}
	return diet
}

func mockRecipeAlternative(c map[string]string) domain.RecipeAlternative {
	recipe := pickRecipe(c["MEAL_TYPE"], 0, c["CURRENT_NAME"])
	return domain.RecipeAlternative{Recipe: withTargetKcal(recipe, atoiOr(c["MEAL_TARGET_KCAL"], 0))}
}

// --- Exercise alternative ---

var mockAlternativeExercises = []domain.Exercise{
	{Name: "Press de pecho en máquina", MuscleGroup: "Pecho", Sets: 3, Reps: intPtr(12), RestSeconds: 75, SuggestedWeightKg: floatPtr(20), Instructions: "Ajusta el asiento para que las manijas queden a la altura del pecho y empuja de forma controlada."},
	{Name: "Flexiones de brazos con apoyo de rodillas", MuscleGroup: "Pecho", Sets: 3, Reps: intPtr(10), RestSeconds: 60, Instructions: "Apoya las rodillas en el piso, mantén el abdomen firme y baja el pecho hasta casi tocar el suelo."},
	{Name: "Plancha lateral", MuscleGroup: "Abdomen", Sets: 3, DurationSeconds: intPtr(30), RestSeconds: 45, Instructions: "Apóyate en el antebrazo y mantén la cadera elevada en línea con el cuerpo."},
}

func mockExerciseAlternative(c map[string]string) domain.ExerciseAlternative {
	current := strings.TrimSpace(c["CURRENT_NAME"])
	for _, ex := range mockAlternativeExercises {
		if !strings.EqualFold(ex.Name, current) {
			return domain.ExerciseAlternative{Exercise: ex}
		}
	}
	return domain.ExerciseAlternative{Exercise: mockAlternativeExercises[0]}
}
