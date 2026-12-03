package domain

import (
	"fmt"
	"strings"
)

// --- Enumerations shared with the gateway / Android contract ---

// DaysOfWeek lists the valid day_of_week values in calendar order (Monday first).
var DaysOfWeek = []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY"}

// Routine day types.
const (
	DayTypeTraining = "TRAINING"
	DayTypeRest     = "REST"
)

// MealTypes lists the valid meal type values.
var MealTypes = []string{"BREAKFAST", "LUNCH", "DINNER", "SNACK"}

// IngredientUnits lists the valid ingredient unit values.
var IngredientUnits = []string{"G", "ML"}

// ExerciseAlternativeReasons lists the valid reasons for GENERATE_EXERCISE_ALTERNATIVE.
var ExerciseAlternativeReasons = []string{"DISLIKE", "NO_EQUIPMENT", "PAIN", "TOO_HARD", "TOO_EASY"}

// RecipeAlternativeReasons lists the valid reasons for GENERATE_RECIPE_ALTERNATIVE.
var RecipeAlternativeReasons = []string{"DISLIKE", "NO_INGREDIENTS", "TOO_ELABORATE", "DIET_MISMATCH"}

// IsOneOf reports whether value is exactly one of the allowed values.
func IsOneOf(value string, allowed []string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}

// --- Strict LLM Output Schemas (plan request types) ---

// Exercise is a single prescribed exercise. Exactly one of Reps or DurationSeconds is set.
type Exercise struct {
	Name              string   `json:"name"`
	MuscleGroup       string   `json:"muscle_group"`
	Sets              int      `json:"sets"`
	Reps              *int     `json:"reps"`
	DurationSeconds   *int     `json:"duration_seconds"`
	RestSeconds       int      `json:"rest_seconds"`
	SuggestedWeightKg *float64 `json:"suggested_weight_kg"`
	Instructions      string   `json:"instructions"`
}

// Ingredient is a single recipe ingredient with a metric amount.
type Ingredient struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"` // G | ML
}

// Nutrition holds energy and macronutrients (per serving, or a daily target).
type Nutrition struct {
	Kcal     int     `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
}

// Recipe is a structured recipe with metric ingredients and per-serving nutrition.
type Recipe struct {
	Name        string       `json:"name"`
	Ingredients []Ingredient `json:"ingredients"`
	Steps       []string     `json:"steps"`
	PrepMinutes int          `json:"prep_minutes"`
	PerServing  Nutrition    `json:"per_serving"`
}

// RoutineDay is one day of a weekly routine.
type RoutineDay struct {
	DayOfWeek string     `json:"day_of_week"`
	Type      string     `json:"type"`  // TRAINING | REST
	Title     *string    `json:"title"` // null on REST days
	Exercises []Exercise `json:"exercises"`
}

// WeeklyRoutine defines the strict schema for GENERATE_WEEKLY_ROUTINE.
type WeeklyRoutine struct {
	Days []RoutineDay `json:"days"`
}

// Meal is one meal of a diet day.
type Meal struct {
	Type   string `json:"type"` // BREAKFAST | LUNCH | DINNER | SNACK
	Recipe Recipe `json:"recipe"`
}

// DietDay defines the strict schema for GENERATE_DIET_DAY.
type DietDay struct {
	DayOfWeek string `json:"day_of_week"`
	Meals     []Meal `json:"meals"`
}

// ExerciseAlternative defines the strict schema for GENERATE_EXERCISE_ALTERNATIVE.
type ExerciseAlternative struct {
	Exercise Exercise `json:"exercise"`
}

// RecipeAlternative defines the strict schema for GENERATE_RECIPE_ALTERNATIVE.
type RecipeAlternative struct {
	Recipe Recipe `json:"recipe"`
}

// --- Typed task parameters (decoded from TaskPayload.Parameters) ---

// WeeklyRoutineParams are the parameters of GENERATE_WEEKLY_ROUTINE.
type WeeklyRoutineParams struct {
	Language string `json:"language"`
	Comment  string `json:"comment"`
}

// MealSlot is one requested meal of a diet day.
type MealSlot struct {
	Type       string `json:"type"`
	TargetKcal int    `json:"target_kcal"`
}

// DietDayParams are the parameters of GENERATE_DIET_DAY.
type DietDayParams struct {
	Language         string     `json:"language"`
	Comment          string     `json:"comment"`
	DayOfWeek        string     `json:"day_of_week"`
	NutritionTarget  Nutrition  `json:"nutrition_target"`
	MealSlots        []MealSlot `json:"meal_slots"`
	AvoidRecipeNames []string   `json:"avoid_recipe_names"`
}

// MealSlotTypes returns the slot types in request order.
func (p DietDayParams) MealSlotTypes() []string {
	types := make([]string, 0, len(p.MealSlots))
	for _, s := range p.MealSlots {
		types = append(types, s.Type)
	}
	return types
}

// ExerciseAlternativeParams are the parameters of GENERATE_EXERCISE_ALTERNATIVE.
type ExerciseAlternativeParams struct {
	Language            string   `json:"language"`
	Comment             string   `json:"comment"`
	Reason              string   `json:"reason"`
	DayTitle            *string  `json:"day_title"`
	CurrentExercise     Exercise `json:"current_exercise"`
	OtherExercisesToday []string `json:"other_exercises_today"`
}

// RecipeAlternativeParams are the parameters of GENERATE_RECIPE_ALTERNATIVE.
type RecipeAlternativeParams struct {
	Language        string   `json:"language"`
	Comment         string   `json:"comment"`
	Reason          string   `json:"reason"`
	MealType        string   `json:"meal_type"`
	MealTargetKcal  int      `json:"meal_target_kcal"`
	CurrentRecipe   Recipe   `json:"current_recipe"`
	OtherMealsToday []string `json:"other_meals_today"`
}

// validatePlanParameters checks the request-shape parameters of the plan request types,
// so malformed tasks fail fast with INVALID_PAYLOAD instead of reaching the LLM.
func (t *TaskPayload) validatePlanParameters() error {
	switch t.RequestType {
	case RequestTypeWeeklyRoutine:
		var p WeeklyRoutineParams
		if err := t.DecodeParameters(&p); err != nil {
			return err
		}
		if t.UserProfile.DaysPerWeek < 0 || t.UserProfile.DaysPerWeek > 7 {
			return fmt.Errorf("user_profile.days_per_week must be between 0 and 7, got %d", t.UserProfile.DaysPerWeek)
		}

	case RequestTypeDietDay:
		var p DietDayParams
		if err := t.DecodeParameters(&p); err != nil {
			return err
		}
		if !IsOneOf(p.DayOfWeek, DaysOfWeek) {
			return fmt.Errorf("parameters.day_of_week must be one of %v, got %q", DaysOfWeek, p.DayOfWeek)
		}
		if len(p.MealSlots) == 0 {
			return fmt.Errorf("parameters.meal_slots must contain at least one slot")
		}
		for i, slot := range p.MealSlots {
			if !IsOneOf(slot.Type, MealTypes) {
				return fmt.Errorf("parameters.meal_slots[%d].type must be one of %v, got %q", i, MealTypes, slot.Type)
			}
			if slot.TargetKcal < 0 {
				return fmt.Errorf("parameters.meal_slots[%d].target_kcal cannot be negative", i)
			}
		}

	case RequestTypeExerciseAlternative:
		var p ExerciseAlternativeParams
		if err := t.DecodeParameters(&p); err != nil {
			return err
		}
		if !IsOneOf(p.Reason, ExerciseAlternativeReasons) {
			return fmt.Errorf("parameters.reason must be one of %v, got %q", ExerciseAlternativeReasons, p.Reason)
		}
		if strings.TrimSpace(p.CurrentExercise.Name) == "" {
			return fmt.Errorf("parameters.current_exercise.name is required")
		}

	case RequestTypeRecipeAlternative:
		var p RecipeAlternativeParams
		if err := t.DecodeParameters(&p); err != nil {
			return err
		}
		if !IsOneOf(p.Reason, RecipeAlternativeReasons) {
			return fmt.Errorf("parameters.reason must be one of %v, got %q", RecipeAlternativeReasons, p.Reason)
		}
		if !IsOneOf(p.MealType, MealTypes) {
			return fmt.Errorf("parameters.meal_type must be one of %v, got %q", MealTypes, p.MealType)
		}
		if strings.TrimSpace(p.CurrentRecipe.Name) == "" {
			return fmt.Errorf("parameters.current_recipe.name is required")
		}
	}
	return nil
}
