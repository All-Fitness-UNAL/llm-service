package strategy

import (
	"encoding/json"
	"fmt"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
	"github.com/All-Fitness-UNAL/llm-service/internal/prompt"
)

// ExerciseAlternativeStrategy handles GENERATE_EXERCISE_ALTERNATIVE requests.
type ExerciseAlternativeStrategy struct {
	tm *prompt.TemplateManager
}

// NewExerciseAlternativeStrategy creates a new ExerciseAlternativeStrategy.
func NewExerciseAlternativeStrategy(tm *prompt.TemplateManager) *ExerciseAlternativeStrategy {
	return &ExerciseAlternativeStrategy{tm: tm}
}

func (s *ExerciseAlternativeStrategy) RequestType() domain.RequestType {
	return domain.RequestTypeExerciseAlternative
}

func (s *ExerciseAlternativeStrategy) BuildMessages(task *domain.TaskPayload) ([]openrouter.ChatMessage, error) {
	var params domain.ExerciseAlternativeParams
	if err := task.DecodeParameters(&params); err != nil {
		return nil, err
	}

	return renderPlanMessages(s.tm, "exercise_alternative_v1.tmpl", planView{
		TaskPayload: task,
		Params:      params,
		Constraints: s.constraints(params),
	})
}

func (s *ExerciseAlternativeStrategy) constraints(params domain.ExerciseAlternativeParams) string {
	return formatConstraints(domain.RequestTypeExerciseAlternative,
		constraintLine{"REASON", params.Reason},
		constraintLine{"CURRENT_NAME", params.CurrentExercise.Name},
		constraintLine{"NAME_MUST_DIFFER_FROM_CURRENT", "true"},
	)
}

func (s *ExerciseAlternativeStrategy) ValidateAndParse(raw []byte) (interface{}, error) {
	return s.ValidateAndParseForTask(nil, raw)
}

func (s *ExerciseAlternativeStrategy) ValidateAndParseForTask(task *domain.TaskPayload, raw []byte) (interface{}, error) {
	var params domain.ExerciseAlternativeParams
	if err := decodeParams(task, &params); err != nil {
		return nil, err
	}

	cleaned := CleanJSONResponse(string(raw))

	var wire struct {
		Exercise *wireExercise `json:"exercise"`
	}
	if err := json.Unmarshal(cleaned, &wire); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w", err)
	}

	ex, err := wire.Exercise.toDomain("exercise")
	if err != nil {
		return nil, err
	}
	if task != nil && sameName(ex.Name, params.CurrentExercise.Name) {
		return nil, fmt.Errorf("'exercise.name' must differ from the current exercise %q", params.CurrentExercise.Name)
	}

	return domain.ExerciseAlternative{Exercise: ex}, nil
}

func (s *ExerciseAlternativeStrategy) SchemaDefinition() string {
	return `{
  "exercise": ` + indentFragment(exerciseSchemaFragment, "  ") + `
}`
}

func (s *ExerciseAlternativeStrategy) SchemaDefinitionForTask(task *domain.TaskPayload) string {
	var params domain.ExerciseAlternativeParams
	_ = decodeParams(task, &params)
	return schemaWithConstraints(s.SchemaDefinition(), s.constraints(params))
}
