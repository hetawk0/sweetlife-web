ALTER TABLE users
    ALTER COLUMN mfa_email_backup_enabled SET DEFAULT true;

UPDATE users
SET mfa_email_backup_enabled = true
WHERE platform_role = 'super_admin';
