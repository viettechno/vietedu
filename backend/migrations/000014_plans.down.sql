-- MẤT gói của mọi tổ chức. Giữ lại btree_gist, vì nơi khác có thể đang dùng.
DELETE FROM identity.role_permissions WHERE permission = 'subscription.view';
DROP SCHEMA subscription CASCADE;
