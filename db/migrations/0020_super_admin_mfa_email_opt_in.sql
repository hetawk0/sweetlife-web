ALTER TABLE users
    ADD COLUMN mfa_email_backup_enabled boolean NOT NULL DEFAULT false;
