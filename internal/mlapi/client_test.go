package mlapi

import (
	"strings"
	"testing"
	"time"
)

func TestTimeoutsFromEnv(t *testing.T) {
	t.Setenv("ML_RANK_TIMEOUT", "")
	t.Setenv("ML_INSIGHT_TIMEOUT", "")
	t.Setenv("ML_CHAT_TIMEOUT", "")
	if got, err := TimeoutsFromEnv(); err != nil || got != DefaultTimeouts() {
		t.Errorf("unset: %+v, %v; want defaults", got, err)
	}

	t.Setenv("ML_RANK_TIMEOUT", "20m")
	t.Setenv("ML_INSIGHT_TIMEOUT", "600s")
	got, err := TimeoutsFromEnv()
	if err != nil || got.Rank != 20*time.Minute || got.Insight != 10*time.Minute || got.Chat != DefaultTimeouts().Chat {
		t.Errorf("set: %+v, %v", got, err)
	}

	// Неверное значение не обнуляет таймаут: остаётся значение по умолчанию, ошибка называет переменную.
	t.Setenv("ML_RANK_TIMEOUT", "15")
	t.Setenv("ML_CHAT_TIMEOUT", "-1m")
	got, err = TimeoutsFromEnv()
	if err == nil || !strings.Contains(err.Error(), "ML_RANK_TIMEOUT") || !strings.Contains(err.Error(), "ML_CHAT_TIMEOUT") {
		t.Errorf("bad values: err %v", err)
	}
	if got.Rank != DefaultTimeouts().Rank || got.Chat != DefaultTimeouts().Chat || got.Insight != 10*time.Minute {
		t.Errorf("bad values: %+v", got)
	}
}
