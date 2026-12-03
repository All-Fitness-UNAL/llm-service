package strategy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
	"github.com/All-Fitness-UNAL/llm-service/internal/prompt"
)

// WeeklyRoutineStrategy handles GENERATE_WEEKLY_ROUTINE requests.
type WeeklyRoutineStrategy struct {
	tm *prompt.TemplateManager
}

// NewWeeklyRoutineStrategy creates a new WeeklyRoutineStrategy.
func NewWeeklyRoutineStrategy(tm *prompt.TemplateManager) *WeeklyRoutineStrategy {
	return &WeeklyRoutineStrategy{tm: tm}
}

func (s *WeeklyRoutineStrategy) RequestType() domain.RequestType {
	return domain.RequestTypeWeeklyRoutine
}

func (s *WeeklyRoutineStrategy) BuildMessages(task *domain.TaskPayload) ([]openrouter.ChatMessage, error) {
	var params domain.WeeklyRoutineParams
	if err := task.DecodeParameters(&params); err != nil {
		return nil, err
	}

	return renderPlanMessages(s.tm, "weekly_routine_v1.tmpl", planView{
		TaskPayload: task,
		Params:      params,
		Constraints: s.constraints(task),
	})
}

func (s *WeeklyRoutineStrategy) constraints(task *domain.TaskPayload) string {
	trainingDays := "ANY (choose between 3 and 5 according to goal and level)"
	if task != nil && task.UserProfile.DaysPerWeek > 0 {
		trainingDays = strconv.Itoa(task.UserProfile.DaysPerWeek)
	}
	return formatConstraints(domain.RequestTypeWeeklyRoutine,
		constraintLine{"DAYS_ORDER", strings.Join(domain.DaysOfWeek, ", ")},
		constraintLine{"TRAINING_DAYS_REQUIRED", trainingDays},
	)
}

func (s *WeeklyRoutineStrategy) ValidateAndParse(raw []byte) (interface{}, error) {
	return s.ValidateAndParseForTask(nil, raw)
}

func (s *WeeklyRoutineStrategy) ValidateAndParseForTask(task *domain.TaskPayload, raw []byte) (interface{}, error) {
	cleaned := CleanJSONResponse(string(raw))

	var wire struct {
		Days []struct {
			DayOfWeek string         `json:"day_of_week"`
			Type      string         `json:"type"`
			Title     *string        `json:"title"`
			Exercises []wireExercise `json:"exercises"`
		} `json:"days"`
	}
	if err := json.Unmarshal(cleaned, &wire); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w", err)
	}

	if len(wire.Days) != len(domain.DaysOfWeek) {
		return nil, fmt.Errorf("'days' must contain exactly 7 days (MONDAY to SUNDAY), got %d", len(wire.Days))
	}

	resp := domain.WeeklyRoutine{Days: make([]domain.RoutineDay, 0, len(wire.Days))}
	trainingDays := 0

	for i, d := range wire.Days {
		path := fmt.Sprintf("days[%d]", i)
		if d.DayOfWeek != domain.DaysOfWeek[i] {
			return nil, fmt.Errorf("'%s.day_of_week' must be %s (days in order MONDAY..SUNDAY, each once), got %q", path, domain.DaysOfWeek[i], d.DayOfWeek)
		}

		day := domain.RoutineDay{DayOfWeek: d.DayOfWeek, Type: d.Type, Exercises: []domain.Exercise{}}

		switch d.Type {
		case domain.DayTypeTraining:
			trainingDays++
			title, err := requireString(path+".title", d.Title)
			if err != nil {
				return nil, fmt.Errorf("%w (TRAINING days need a title)", err)
			}
			day.Title = &title
			if len(d.Exercises) == 0 {
				return nil, fmt.Errorf("'%s.exercises' must contain at least one exercise on a TRAINING day", path)
			}
			for j := range d.Exercises {
				ex, err := d.Exercises[j].toDomain(fmt.Sprintf("%s.exercises[%d]", path, j))
				if err != nil {
					return nil, err
				}
				day.Exercises = append(day.Exercises, ex)
			}
		case domain.DayTypeRest:
			if len(d.Exercises) != 0 {
				return nil, fmt.Errorf("'%s.exercises' must be empty on a REST day, got %d", path, len(d.Exercises))
			}
			if d.Title != nil && strings.TrimSpace(*d.Title) != "" {
				title := strings.TrimSpace(*d.Title)
				day.Title = &title
			}
		default:
			return nil, fmt.Errorf("'%s.type' must be TRAINING or REST, got %q", path, d.Type)
		}

		resp.Days = append(resp.Days, day)
	}

	if task != nil && task.UserProfile.DaysPerWeek > 0 && trainingDays != task.UserProfile.DaysPerWeek {
		return nil, fmt.Errorf("number of TRAINING days must equal days_per_week=%d, got %d", task.UserProfile.DaysPerWeek, trainingDays)
	}
	if trainingDays == 0 {
		return nil, fmt.Errorf("the routine must contain at least one TRAINING day")
	}

	return resp, nil
}

func (s *WeeklyRoutineStrategy) SchemaDefinition() string {
	return `{
  "days": [
    {
      "day_of_week": "MONDAY | TUESDAY | WEDNESDAY | THURSDAY | FRIDAY | SATURDAY | SUNDAY (exactly 7 days, in this order, each once)",
      "type": "TRAINING | REST",
      "title": "string (required non-empty on TRAINING days, Spanish), null on REST days",
      "exercises": [
        ` + indentFragment(exerciseSchemaFragment, "        ") + `
      ]
    }
  ]
}
Rules: TRAINING days have >= 1 exercise; REST days have "exercises": [].`
}

func (s *WeeklyRoutineStrategy) SchemaDefinitionForTask(task *domain.TaskPayload) string {
	return schemaWithConstraints(s.SchemaDefinition(), s.constraints(task))
}
