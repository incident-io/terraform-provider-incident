package models

import (
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestConvertAPIType(t *testing.T) {
	t.Run("converts between versions with the same shape", func(t *testing.T) {
		v3 := client.EngineParamBindingV3{
			ArrayValue: &[]client.EngineParamBindingValueV3{
				{Literal: lo.ToPtr("01ABC")},
				{Reference: lo.ToPtr("alert.title")},
			},
		}

		v2 := ConvertAPIType[client.EngineParamBindingV2](v3)

		assert.Equal(t, v3, ConvertAPIType[client.EngineParamBindingV3](v2))
		assert.Equal(t, "01ABC", lo.FromPtr((*v2.ArrayValue)[0].Literal))
		assert.Equal(t, "alert.title", lo.FromPtr((*v2.ArrayValue)[1].Reference))
	})

	t.Run("keeps a nil pointer nil", func(t *testing.T) {
		assert.Nil(t, ConvertAPIType[*client.EngineParamBindingV3]((*client.EngineParamBindingV2)(nil)))
	})

	// The caller sets such a field itself, so this is the behaviour it relies on.
	t.Run("drops a field only one type has", func(t *testing.T) {
		v3 := ConvertAPIType[client.EscalationPathTargetV3](client.EscalationPathTargetV2{
			Id:      "01ABC",
			Type:    client.EscalationPathTargetV2TypeSchedule,
			Urgency: client.EscalationPathTargetV2UrgencyHigh,
		})

		assert.Equal(t, "01ABC", v3.Id)
		assert.Equal(t, client.EscalationPathTargetV3TypeSchedule, v3.Type)
		assert.Empty(t, v3.InterruptionLevel)
	})

	t.Run("returns the zero value for a shape it can't decode", func(t *testing.T) {
		assert.Equal(t, client.EngineParamBindingV3{}, ConvertAPIType[client.EngineParamBindingV3]("not an object"))
	})
}
