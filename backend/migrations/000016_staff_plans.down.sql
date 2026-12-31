DROP POLICY staff_stop ON subscription.periods;
DROP POLICY staff_add ON subscription.periods;
DROP POLICY staff_read ON subscription.periods;
DROP POLICY staff_read ON subscription.usage;
REVOKE SELECT (organization_id, id, plan_id, kind, starts_at, ends_at, stopped_at, created_at),
  INSERT (organization_id, id, plan_id, kind, starts_at, ends_at), UPDATE (stopped_at) ON subscription.periods FROM vietedu_ops;
REVOKE SELECT ON subscription.features, subscription.plans, subscription.plan_features, subscription.usage FROM vietedu_ops;
REVOKE USAGE ON SCHEMA subscription FROM vietedu_ops;
