// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"context"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// SteeringController manages cluster state based on energy signals
type SteeringController struct {
	telemetry  *Telemetry
	calculator *BudgetCalculator
	stopChan   chan struct{}
	onAction   func(mode string)
}

// NewSteeringController creates a new energy steering controller
func NewSteeringController(telemetry *Telemetry, calculator *BudgetCalculator) *SteeringController {
	if calculator == nil {
		calculator = NewBudgetCalculator(nil)
	}
	return &SteeringController{
		telemetry:  telemetry,
		calculator: calculator,
		stopChan:   make(chan struct{}),
	}
}

// SetActionCallback sets a function to be called when an energy mode change is advised
func (s *SteeringController) SetActionCallback(fn func(string)) {
	s.onAction = fn
}

// Start runs the steering control loop
func (s *SteeringController) Start(ctx context.Context) {
	logging.Logger.Sugar().Info("Energy steering controller started")

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopChan:
			return
		case <-ticker.C:
			s.step()
		}
	}
}

// step performs a single steering evaluation
func (s *SteeringController) step() {
	status := s.telemetry.GetLatestStatus()
	if status.Timestamp.IsZero() {
		return
	}

	budget := s.calculator.CalculateAvailablePower(&status)
	actual := status.ClusterPowerWatts

	// Log steering advice and execute actions
	if actual > budget {
		excess := actual - budget
		logging.Logger.Sugar().Warnf("ENERGY EXCEEDED: Cluster using %.2fW but budget is only %.2fW (Excess: %.2fW). ADVICE: Scale down non-critical workloads.",
			actual, budget, excess)

		if s.onAction != nil {
			logging.Logger.Sugar().Info("AUTONOMOUS STEERING: Switching to ECO mode due to power exceedance")
			s.onAction("eco")
		}
	} else if actual < budget*0.6 { // Slightly higher threshold than 0.5 to provide stability
		headroom := budget - actual
		logging.Logger.Sugar().Infof("ENERGY HEADROOM: Cluster using %.2fW with budget of %.2fW (Headroom: %.2fW). ADVICE: Good time for batch jobs or high-performance models.",
			actual, budget, headroom)

		if s.onAction != nil {
			logging.Logger.Sugar().Info("AUTONOMOUS STEERING: Switching to PERFORMANCE mode due to high energy headroom")
			s.onAction("performance")
		}
	} else {
		logging.Logger.Sugar().Infof("ENERGY BALANCED: Cluster using %.2fW within budget of %.2fW.", actual, budget)
	}
}

// Stop stops the steering loop
func (s *SteeringController) Stop() {
	close(s.stopChan)
}
