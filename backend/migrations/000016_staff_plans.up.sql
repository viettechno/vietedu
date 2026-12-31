-- Nhân viên nội bộ xem, bật và dừng gói của trung tâm. Cần quyền subscription.manage; người chỉ hỗ trợ không thấy gì.
GRANT USAGE ON SCHEMA subscription TO vietedu_ops;
GRANT SELECT ON subscription.features, subscription.plans, subscription.plan_features, subscription.usage TO vietedu_ops;
-- Không cấp cột trial_user_id: việc bán gói không cần biết ai đã dùng thử.
GRANT SELECT (organization_id, id, plan_id, kind, starts_at, ends_at, stopped_at, created_at),
  INSERT (organization_id, id, plan_id, kind, starts_at, ends_at), UPDATE (stopped_at) ON subscription.periods TO vietedu_ops;

CREATE POLICY staff_read ON subscription.usage FOR SELECT TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'subscription.manage'));
CREATE POLICY staff_read ON subscription.periods FOR SELECT TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'subscription.manage'));
CREATE POLICY staff_add ON subscription.periods FOR INSERT TO vietedu_ops
  WITH CHECK (kind <> 'TRIAL' AND ops.has_permission(ops.current_staff(), 'subscription.manage'));
-- Kỳ đã dừng thì không mở lại hay dời ngày dừng: bật kỳ mới.
CREATE POLICY staff_stop ON subscription.periods FOR UPDATE TO vietedu_ops
  USING (stopped_at IS NULL AND ops.has_permission(ops.current_staff(), 'subscription.manage'))
  WITH CHECK (stopped_at IS NOT NULL);
