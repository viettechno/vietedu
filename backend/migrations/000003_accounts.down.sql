-- XÓA mọi lời mời và link email đang chờ. Tài khoản và tư cách thành viên vẫn còn.
DROP FUNCTION identity.find_invitation(bytea);
DROP POLICY find_by_token ON identity.organizations;
DROP TABLE identity.invitations;
DROP TABLE identity.email_tokens;
DELETE FROM identity.role_permissions;
