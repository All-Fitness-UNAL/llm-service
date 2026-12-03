package strategy

import (
	"strings"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
)

// Strategy defines the interface for task-specific prompt construction and output validation.
type Strategy interface {
	// RequestType returns the specific task type handled by this strategy.
	RequestType() domain.RequestType

	// BuildMessages constructs the chat messages (system & user prompts) using templates.
	BuildMessages(task *domain.TaskPayload) ([]openrouter.ChatMessage, error)

	// ValidateAndParse parses raw LLM output into a typed struct and checks strict schema constraints.
	ValidateAndParse(raw []byte) (interface{}, error)

	// SchemaDefinition returns a human-readable schema string for repair prompts.
	SchemaDefinition() string
}

// TaskAwareStrategy is an optional extension of Strategy for request types whose
// validation depends on the originating task (e.g. days_per_week, meal_slots, the
// item being replaced). Strategies that do not need the task only implement Strategy.
type TaskAwareStrategy interface {
	Strategy

	// ValidateAndParseForTask is ValidateAndParse plus the task-dependent rules.
	ValidateAndParseForTask(task *domain.TaskPayload, raw []byte) (interface{}, error)

	// SchemaDefinitionForTask returns the schema plus the task-specific constraints,
	// so repair prompts can restate them.
	SchemaDefinitionForTask(task *domain.TaskPayload) string
}

// ValidateForTask validates raw output with the task-aware rules when the strategy supports them.
func ValidateForTask(s Strategy, task *domain.TaskPayload, raw []byte) (interface{}, error) {
	if ta, ok := s.(TaskAwareStrategy); ok {
		return ta.ValidateAndParseForTask(task, raw)
	}
	return s.ValidateAndParse(raw)
}

// SchemaForTask returns the task-specific schema when the strategy supports it.
func SchemaForTask(s Strategy, task *domain.TaskPayload) string {
	if ta, ok := s.(TaskAwareStrategy); ok {
		return ta.SchemaDefinitionForTask(task)
	}
	return s.SchemaDefinition()
}

// CleanJSONResponse strips possible markdown fences (` ```json ` or ` ``` `) from LLM output.
func CleanJSONResponse(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	// Remove leading ```json or ```
	if strings.HasPrefix(trimmed, "```json") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
	} else if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```")
	}

	// Remove trailing ```
	trimmed = strings.TrimSuffix(trimmed, "```")

	return []byte(strings.TrimSpace(trimmed))
}
