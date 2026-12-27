package httpapi

import (
	"context"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
)

func (s *Server) applyAttemptRewards(
	ctx context.Context,
	childID, learningDay string,
	outcomes []pdca.AttemptOutcome,
) (reward.AttemptRewardsBatchResult, error) {
	items := make([]reward.AttemptRewardItem, len(outcomes))
	for i, out := range outcomes {
		items[i] = reward.AttemptRewardItem{
			Stones:         out.StonesAwarded,
			PracticeCapped: out.PracticeStoneCapped,
		}
	}
	res, err := s.deps.Reward.ApplyAttemptRewardsForDay(ctx, childID, learningDay, items)
	if err != nil {
		return reward.AttemptRewardsBatchResult{}, err
	}
	for i := range outcomes {
		outcomes[i].StonesAwarded = res.AdjustedStones[i]
	}
	return res, nil
}
