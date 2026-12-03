-- Перечисления моделей. Метки в порядке объявления констант Go: порядок значим для сравнения и сортировки

-- +goose Up

-- models.TeacherJob
CREATE TYPE teacher_job AS ENUM (
    'assistant',
    'associate_professor',
    'department_head',
    'professor',
    'senior_lecturer',
    'dean'
);

-- models.UserRole
CREATE TYPE user_role AS ENUM (
    'teacher',
    'editor',
    'admin'
);

-- models.GroupType
CREATE TYPE group_type AS ENUM (
    'bachelor_part_time',
    'bachelor_part_time_accelerated',
    'bachelor',
    'specialist_part_time',
    'specialist_part_time_accelerated',
    'specialist',
    'master',
    'master_part_time',
    'postgraduate'
);

-- models.RecordType
CREATE TYPE record_type AS ENUM (
    'lecture',
    'practice',
    'ksr',
    'lab',
    'exam',
    'pass',
    'diff_pass',
    'course_work',
    'course_project',
    'control_work',
    'study_practice',
    'industrial_practice',
    'pre_graduate_practice',
    'thesis',
    'gek',
    'state_exam',
    'thesis_review'
);

-- models.LogSetKind
CREATE TYPE log_set_kind AS ENUM (
    'create',
    'update',
    'delete',
    'restore',
    'batch_edit',
    'import',
    'file_delete',
    'file_restore',
    'revert'
);

-- models.ImportMode
CREATE TYPE import_mode AS ENUM (
    'replace',
    'increment'
);

-- models.StudyForm
CREATE TYPE study_form AS ENUM (
    'full_time',
    'part_time',
    'postgraduate'
);

-- +goose Down

DROP TYPE study_form;
DROP TYPE import_mode;
DROP TYPE log_set_kind;
DROP TYPE record_type;
DROP TYPE group_type;
DROP TYPE user_role;
DROP TYPE teacher_job;
