// Generated from api/openapi.json.
export const routes = {
  "register": {
    "method": "POST",
    "path": "/v1/accounts"
  },
  "verify": {
    "method": "POST",
    "path": "/v1/accounts/verify"
  },
  "login": {
    "method": "POST",
    "path": "/v1/auth/login"
  },
  "enroll": {
    "method": "POST",
    "path": "/v1/auth/totp/enroll"
  },
  "totp": {
    "method": "POST",
    "path": "/v1/auth/totp/verify"
  },
  "recover": {
    "method": "POST",
    "path": "/v1/auth/totp/recover"
  },
  "logout": {
    "method": "POST",
    "path": "/v1/auth/logout"
  },
  "refresh": {
    "method": "POST",
    "path": "/v1/auth/refresh"
  },
  "password": {
    "method": "POST",
    "path": "/v1/auth/password"
  },
  "me": {
    "method": "GET",
    "path": "/v1/accounts/me"
  },
  "projects": {
    "method": "GET",
    "path": "/v1/projects"
  },
  "createProject": {
    "method": "POST",
    "path": "/v1/projects"
  },
  "project": {
    "method": "GET",
    "path": "/v1/projects/{project}"
  },
  "editProject": {
    "method": "PATCH",
    "path": "/v1/projects/{project}"
  },
  "archive": {
    "method": "POST",
    "path": "/v1/projects/{project}/archive"
  },
  "permissions": {
    "method": "GET",
    "path": "/v1/projects/{project}/permissions"
  },
  "members": {
    "method": "GET",
    "path": "/v1/projects/{project}/memberships"
  },
  "remove": {
    "method": "POST",
    "path": "/v1/projects/{project}/memberships/{id}/revoke"
  },
  "role": {
    "method": "PATCH",
    "path": "/v1/projects/{project}/memberships/{id}"
  },
  "invite": {
    "method": "POST",
    "path": "/v1/projects/{project}/invitations"
  },
  "invites": {
    "method": "GET",
    "path": "/v1/projects/{project}/invitations"
  },
  "revokeInvite": {
    "method": "POST",
    "path": "/v1/projects/{project}/invitations/{id}/revoke"
  },
  "redeem": {
    "method": "POST",
    "path": "/v1/projects/{project}/invitations/redeem"
  },
  "offer": {
    "method": "POST",
    "path": "/v1/projects/{project}/ownership-transfers"
  },
  "transfers": {
    "method": "GET",
    "path": "/v1/projects/{project}/ownership-transfers"
  },
  "accept": {
    "method": "POST",
    "path": "/v1/projects/{project}/ownership-transfers/{id}/accept"
  },
  "cancel": {
    "method": "POST",
    "path": "/v1/projects/{project}/ownership-transfers/{id}/cancel"
  },
  "presets": {
    "method": "GET",
    "path": "/v1/projects/{project}/presets"
  },
  "config": {
    "method": "GET",
    "path": "/v1/projects/{project}/config"
  },
  "publish": {
    "method": "POST",
    "path": "/v1/projects/{project}/config/versions/publish"
  },
  "channel": {
    "method": "POST",
    "path": "/v1/projects/{project}/integrations/telegram"
  },
  "rotateChannel": {
    "method": "POST",
    "path": "/v1/projects/{project}/integrations/telegram/{id}/rotate"
  },
  "disableChannel": {
    "method": "POST",
    "path": "/v1/projects/{project}/integrations/telegram/{id}/disable"
  },
  "tickets": {
    "method": "GET",
    "path": "/v1/projects/{project}/conversations"
  },
  "createTicket": {
    "method": "POST",
    "path": "/v1/projects/{project}/conversations"
  },
  "ticket": {
    "method": "GET",
    "path": "/v1/projects/{project}/conversations/{id}"
  },
  "editTicket": {
    "method": "PATCH",
    "path": "/v1/projects/{project}/conversations/{id}"
  },
  "claim": {
    "method": "POST",
    "path": "/v1/projects/{project}/conversations/{id}/claim"
  },
  "assign": {
    "method": "POST",
    "path": "/v1/projects/{project}/conversations/{id}/assignment"
  },
  "transition": {
    "method": "POST",
    "path": "/v1/projects/{project}/conversations/{id}/transitions"
  },
  "history": {
    "method": "GET",
    "path": "/v1/projects/{project}/conversations/{id}/history"
  },
  "send": {
    "method": "POST",
    "path": "/v1/projects/{project}/conversations/{id}/messages"
  },
  "messages": {
    "method": "GET",
    "path": "/v1/projects/{project}/conversations/{id}/messages"
  },
  "notifications": {
    "method": "GET",
    "path": "/v1/projects/{project}/notifications"
  },
  "audit": {
    "method": "GET",
    "path": "/v1/projects/{project}/audit"
  },
  "reserveFile": {
    "method": "POST",
    "path": "/v1/projects/{project}/attachments"
  },
  "fileStatus": {
    "method": "GET",
    "path": "/v1/projects/{project}/attachments/{id}"
  },
  "deleteFile": {
    "method": "DELETE",
    "path": "/v1/projects/{project}/attachments/{id}"
  },
  "uploadFile": {
    "method": "PUT",
    "path": "/v1/projects/{project}/attachments/{id}/upload"
  },
  "downloadFile": {
    "method": "GET",
    "path": "/v1/projects/{project}/attachments/{id}/content"
  },
  "settings": {
    "method": "GET",
    "path": "/v1/projects/{project}/settings"
  },
  "workflow": {
    "method": "GET",
    "path": "/v1/projects/{project}/workflows"
  },
  "setWorkflow": {
    "method": "POST",
    "path": "/v1/projects/{project}/workflows/publish"
  },
  "automation": {
    "method": "POST",
    "path": "/v1/projects/{project}/automations/assignment"
  },
  "retention": {
    "method": "PUT",
    "path": "/v1/projects/{project}/settings/retention"
  },
  "preference": {
    "method": "PUT",
    "path": "/v1/projects/{project}/preferences"
  },
  "webhook": {
    "method": "POST",
    "path": "/v1/projects/{project}/webhooks"
  },
  "webhooks": {
    "method": "GET",
    "path": "/v1/projects/{project}/webhooks"
  },
  "disableWebhook": {
    "method": "POST",
    "path": "/v1/projects/{project}/webhooks/{id}/revoke"
  },
  "sla": {
    "method": "POST",
    "path": "/v1/projects/{project}/sla-policies"
  },
  "draft": {
    "method": "POST",
    "path": "/v1/projects/{project}/config/versions"
  },
  "publishDraft": {
    "method": "POST",
    "path": "/v1/projects/{project}/config/versions/{id}/publish"
  },
  "resetStart": {
    "method": "POST",
    "path": "/v1/auth/password/reset"
  },
  "resetFinish": {
    "method": "POST",
    "path": "/v1/auth/password/reset/confirm"
  },
  "sessionList": {
    "method": "GET",
    "path": "/v1/auth/sessions"
  },
  "sessionRevoke": {
    "method": "DELETE",
    "path": "/v1/auth/sessions/{id}"
  },
  "roles": {
    "method": "GET",
    "path": "/v1/projects/{project}/roles"
  },
  "deliveries": {
    "method": "GET",
    "path": "/v1/projects/{project}/deliveries"
  },
  "resolveDelivery": {
    "method": "POST",
    "path": "/v1/projects/{project}/deliveries/{id}/resolve"
  },
  "alive": {
    "method": "GET",
    "path": "/health/live"
  },
  "ready": {
    "method": "GET",
    "path": "/health/ready"
  },
  "telegramUpdate": {
    "method": "POST",
    "path": "/ingress/telegram/{project}/{id}"
  },
  "openapi": {
    "method": "GET",
    "path": "/openapi.json"
  },
  "channels": {
    "method": "GET",
    "path": "/v1/projects/{project}/channels"
  },
  "exportStart": {
    "method": "POST",
    "path": "/v1/projects/{project}/exports"
  },
  "exportResult": {
    "method": "GET",
    "path": "/v1/projects/{project}/exports/{id}"
  },
  "customer": {
    "method": "GET",
    "path": "/v1/projects/{project}/customers/{id}"
  },
  "publishPermissions": {
    "method": "POST",
    "path": "/v1/projects/{project}/roles/{role}/publish"
  },
  "diagnostics": {
    "method": "GET",
    "path": "/v1/projects/{project}/diagnostics"
  },
  "automationRules": {
    "method": "GET",
    "path": "/v1/projects/{project}/automations"
  },
  "createAutomationRule": {
    "method": "POST",
    "path": "/v1/projects/{project}/automations"
  },
  "publishAutomationRule": {
    "method": "POST",
    "path": "/v1/projects/{project}/automations/{id}/publish"
  },
  "webhookDetail": {
    "method": "GET",
    "path": "/v1/projects/{project}/webhooks/{id}"
  },
  "editWebhook": {
    "method": "PATCH",
    "path": "/v1/projects/{project}/webhooks/{id}"
  },
  "rotateWebhook": {
    "method": "POST",
    "path": "/v1/projects/{project}/webhooks/{id}/rotate"
  },
  "webhookDeliveries": {
    "method": "GET",
    "path": "/v1/projects/{project}/webhooks/{id}/deliveries"
  },
  "analytics": {
    "method": "GET",
    "path": "/v1/projects/{project}/analytics"
  }
} as const
