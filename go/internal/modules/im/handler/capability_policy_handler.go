package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

const capabilityPolicyPath = "/v1/im/capability-policy"

// CapabilityPolicyService is the policy administration use-case port consumed
// by the handler.
type CapabilityPolicyService interface {
	GetCurrentPolicy(ctx context.Context, appID string) (imdomain.CapabilityPolicyCurrent, error)
	UpdatePolicy(ctx context.Context, input imdomain.CapabilityPolicyUpdateInput) (imdomain.CapabilityPolicyUpdateResult, error)
}

// CapabilityPolicyHandler serves the capability policy administration routes.
type CapabilityPolicyHandler struct {
	policies CapabilityPolicyService
	admin    imdomain.PolicyAdminAuthorizer
}

// NewCapabilityPolicyHandler constructs the policy administration handler.
func NewCapabilityPolicyHandler(policies CapabilityPolicyService, admin imdomain.PolicyAdminAuthorizer) *CapabilityPolicyHandler {
	return &CapabilityPolicyHandler{policies: policies, admin: admin}
}

// Register registers the capability policy routes on router.
func (h *CapabilityPolicyHandler) Register(router gin.IRoutes) {
	router.GET(capabilityPolicyPath, h.handleGetCapabilityPolicy)
	router.PUT(capabilityPolicyPath, h.handlePutCapabilityPolicy)
}

func (h *CapabilityPolicyHandler) handleGetCapabilityPolicy(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)
	if err := h.authorizeAdmin(c.Request.Context(), identity); err != nil {
		failOperation(c, op, err)
		return
	}
	current, err := h.policies.GetCurrentPolicy(c.Request.Context(), identity.AppID)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	response.OK(c.Writer, capabilityPolicyResponseFromSnapshot(current.Version, current.Snapshot))
	op.finish("success", "")
}

func (h *CapabilityPolicyHandler) handlePutCapabilityPolicy(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)
	if err := h.authorizeAdmin(c.Request.Context(), identity); err != nil {
		failOperation(c, op, err)
		return
	}
	req, err := httpx.BindJSON[updateCapabilityPolicyRequest](c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	if err := req.validate(); err != nil {
		failOperation(c, op, err)
		return
	}
	result, err := h.policies.UpdatePolicy(
		c.Request.Context(),
		req.toInput(identity, requestid.FromContext(c.Request.Context())),
	)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	response.OK(c.Writer, capabilityPolicyResponseFromSnapshot(result.Version, result.Snapshot))
	op.finish("success", "")
}

func (h *CapabilityPolicyHandler) authorizeAdmin(ctx context.Context, identity requestcontext.Identity) error {
	return h.admin.AuthorizePolicyAdmin(ctx, imdomain.PolicyAdminInput{
		AppID:         identity.AppID,
		PrincipalID:   identity.PrincipalID,
		PrincipalType: imdomain.ParticipantType(identity.PrincipalType),
		Scopes:        append([]string(nil), identity.Scopes...),
	})
}
