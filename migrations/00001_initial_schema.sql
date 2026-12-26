-- +goose Up

-- Lets a GiST exclusion constraint compare plain columns (room_id WITH =).
CREATE EXTENSION IF NOT EXISTS btree_gist;

--  
-- People
-- 

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         text    NOT NULL,
    full_name     text    NOT NULL,
    password_hash text    NOT NULL,
    role          text    NOT NULL CHECK (role IN ('admin', 'teacher', 'student')),
    language      text    NOT NULL DEFAULT 'en',
    active        boolean NOT NULL DEFAULT true
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

-- A teacher can exist (for example after an import) before getting an account.
CREATE TABLE teachers (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code      text    NOT NULL UNIQUE,
    full_name text    NOT NULL,
    user_id   bigint  UNIQUE REFERENCES users (id),
    active    boolean NOT NULL DEFAULT true
);

--  
-- Catalog
--  

CREATE TABLE programs (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code   text    NOT NULL UNIQUE,
    name   text    NOT NULL,
    active boolean NOT NULL DEFAULT true
);

-- One row is one study group, for example SE-2301. A program can have several
-- groups in one year of study. The documents and the solver call it a cohort.
CREATE TABLE groups (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    program_id    bigint  NOT NULL REFERENCES programs (id),
    code          text    NOT NULL UNIQUE,
    year_of_study integer NOT NULL CHECK (year_of_study > 0),
    active        boolean NOT NULL DEFAULT true
);
CREATE INDEX groups_program_id_idx ON groups (program_id);

CREATE TABLE students (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id  bigint NOT NULL UNIQUE REFERENCES users (id),
    group_id bigint NOT NULL REFERENCES groups (id)
);
CREATE INDEX students_group_id_idx ON students (group_id);

CREATE TABLE courses (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code   text    NOT NULL UNIQUE,
    name   text    NOT NULL,
    active boolean NOT NULL DEFAULT true
);

CREATE TABLE buildings (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code   text    NOT NULL UNIQUE,
    name   text    NOT NULL,
    active boolean NOT NULL DEFAULT true
);

CREATE TABLE floors (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    building_id bigint  NOT NULL REFERENCES buildings (id),
    number      integer NOT NULL,
    svg_plan    text,
    active      boolean NOT NULL DEFAULT true,
    UNIQUE (building_id, number)
);

CREATE TABLE rooms (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    floor_id       bigint  NOT NULL REFERENCES floors (id),
    code           text    NOT NULL UNIQUE,
    type           text    NOT NULL CHECK (type IN ('lecture', 'computer', 'laboratory', 'other')),
    capacity       integer NOT NULL CHECK (capacity > 0),
    features       text[]  NOT NULL DEFAULT '{}',
    bookable       boolean NOT NULL DEFAULT true,
    svg_element_id text,
    active         boolean NOT NULL DEFAULT true
);
CREATE INDEX rooms_floor_id_idx ON rooms (floor_id);

--  
-- Term and weekly time grid. The grid is data, not code (FR-CAT-02).
--  

CREATE TABLE terms (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code                 text NOT NULL UNIQUE,
    name                 text NOT NULL,
    starts_on            date NOT NULL,
    ends_on              date NOT NULL,
    enrollment_opens_at  timestamptz,
    enrollment_closes_at timestamptz,
    -- Weights of the soft rules S1-S5 (FR-CON-03).
    w1 double precision NOT NULL DEFAULT 1 CHECK (w1 >= 0 AND w1 < 'Infinity'),
    w2 double precision NOT NULL DEFAULT 1 CHECK (w2 >= 0 AND w2 < 'Infinity'),
    w3 double precision NOT NULL DEFAULT 1 CHECK (w3 >= 0 AND w3 < 'Infinity'),
    w4 double precision NOT NULL DEFAULT 1 CHECK (w4 >= 0 AND w4 < 'Infinity'),
    w5 double precision NOT NULL DEFAULT 1 CHECK (w5 >= 0 AND w5 < 'Infinity'),
    CHECK (ends_on > starts_on),
    -- Both ends of the enrollment window are set, or neither.
    CONSTRAINT terms_enrollment_window_check CHECK (
        num_nulls(enrollment_opens_at, enrollment_closes_at) <> 1
        AND enrollment_closes_at > enrollment_opens_at
    )
);

CREATE TABLE term_holidays (
    term_id bigint NOT NULL REFERENCES terms (id) ON DELETE CASCADE,
    day     date   NOT NULL,
    name    text   NOT NULL DEFAULT '',
    PRIMARY KEY (term_id, day)
);

-- day and pair start from 0, as in the solver: (0, 1) is Monday, second pair.
CREATE TABLE time_slots (
    term_id   bigint  NOT NULL REFERENCES terms (id) ON DELETE CASCADE,
    day       integer NOT NULL CHECK (day BETWEEN 0 AND 6),
    pair      integer NOT NULL CHECK (pair >= 0),
    starts_at time    NOT NULL,
    ends_at   time    NOT NULL,
    PRIMARY KEY (term_id, day, pair),
    CHECK (ends_at > starts_at)
);

CREATE TABLE teacher_constraints (
    teacher_id bigint  NOT NULL REFERENCES teachers (id),
    term_id    bigint  NOT NULL,
    day        integer NOT NULL,
    pair       integer NOT NULL,
    kind       text    NOT NULL CHECK (kind IN ('unavailable', 'prefer', 'avoid')),
    weight     integer,
    reason     text,
    PRIMARY KEY (teacher_id, term_id, day, pair),
    FOREIGN KEY (term_id, day, pair) REFERENCES time_slots (term_id, day, pair),
    -- "unavailable" is a hard rule without a weight, preferences weigh 1-3.
    CONSTRAINT teacher_constraints_weight_check CHECK (
        (kind = 'unavailable' AND weight IS NULL)
        OR (kind <> 'unavailable' AND weight IS NOT NULL AND weight BETWEEN 1 AND 3)
    )
);

-- Which courses a group takes in a term. Whether a course has a single stream
-- for the group is derived from stream_groups and not stored (FR-CAT-07).
CREATE TABLE curriculum (
    term_id   bigint NOT NULL REFERENCES terms (id),
    group_id bigint NOT NULL REFERENCES groups (id),
    course_id bigint NOT NULL REFERENCES courses (id),
    PRIMARY KEY (term_id, group_id, course_id)
);

--  
-- Streams and their weekly sessions
--  

CREATE TABLE streams (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    term_id    bigint  NOT NULL REFERENCES terms (id),
    course_id  bigint  NOT NULL REFERENCES courses (id),
    teacher_id bigint  NOT NULL REFERENCES teachers (id),
    code       text    NOT NULL,
    capacity   integer NOT NULL CHECK (capacity > 0),
    enrolled   integer NOT NULL DEFAULT 0 CHECK (enrolled >= 0),
    active     boolean NOT NULL DEFAULT true,
    UNIQUE (term_id, code),
    -- Targets of the composite foreign keys below.
    UNIQUE (id, term_id, teacher_id),
    UNIQUE (id, term_id, course_id),
    CONSTRAINT streams_enrolled_within_capacity CHECK (enrolled <= capacity)
);
CREATE INDEX streams_course_id_idx ON streams (course_id);
CREATE INDEX streams_teacher_id_idx ON streams (teacher_id);

CREATE TABLE stream_groups (
    stream_id bigint NOT NULL REFERENCES streams (id) ON DELETE CASCADE,
    group_id bigint NOT NULL REFERENCES groups (id),
    PRIMARY KEY (stream_id, group_id)
);
CREATE INDEX stream_groups_group_id_idx ON stream_groups (group_id);

-- A session is held per_week times a week, duration_pairs pairs in a row.
-- term_id and teacher_id repeat the stream's values, and the foreign key keeps
-- them equal, so an assignment cannot name a wrong teacher.
CREATE TABLE sessions (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stream_id      bigint  NOT NULL,
    term_id        bigint  NOT NULL,
    teacher_id     bigint  NOT NULL,
    type           text    NOT NULL CHECK (type IN ('lecture', 'practice', 'lab')),
    room_type      text    NOT NULL CHECK (room_type IN ('lecture', 'computer', 'laboratory', 'other')),
    duration_pairs integer NOT NULL DEFAULT 1 CHECK (duration_pairs > 0),
    per_week       integer NOT NULL DEFAULT 1 CHECK (per_week > 0),
    FOREIGN KEY (stream_id, term_id, teacher_id)
        REFERENCES streams (id, term_id, teacher_id) ON UPDATE CASCADE ON DELETE CASCADE,
    UNIQUE (id, term_id, teacher_id, duration_pairs)
);
CREATE INDEX sessions_stream_id_idx ON sessions (stream_id);

--  
-- Generation runs, schedule versions and assignments
--  

CREATE TABLE generation_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    term_id     bigint NOT NULL REFERENCES terms (id),
    status      text   NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'feasible', 'infeasible', 'failed', 'cancelled')),
    params      jsonb  NOT NULL DEFAULT '{}', -- seed, workers, time limit, weights
    report      jsonb,                        -- infeasibility report
    created_by  bigint REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (id, term_id)
);
-- One active run per term (FR-SCH-02).
CREATE UNIQUE INDEX generation_runs_one_active_per_term
    ON generation_runs (term_id) WHERE status IN ('queued', 'running');

CREATE TABLE schedule_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    term_id      bigint NOT NULL REFERENCES terms (id),
    run_id       bigint,
    status       text   NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'review', 'published')),
    metrics      jsonb  NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    FOREIGN KEY (run_id, term_id) REFERENCES generation_runs (id, term_id),
    UNIQUE (id, term_id),
    CHECK ((status = 'published') = (published_at IS NOT NULL))
);
CREATE UNIQUE INDEX schedule_versions_one_published_per_term
    ON schedule_versions (term_id) WHERE status = 'published';

-- One weekly occurrence of a session, placed in a room and slot. pairs covers
-- every occupied pair, so a two-pair lab also blocks its second pair.
CREATE TABLE assignments (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    version_id     bigint  NOT NULL,
    term_id        bigint  NOT NULL,
    session_id     bigint  NOT NULL,
    occurrence     integer NOT NULL DEFAULT 0 CHECK (occurrence >= 0), -- 0 .. per_week - 1
    teacher_id     bigint  NOT NULL,
    room_id        bigint  NOT NULL REFERENCES rooms (id),
    day            integer NOT NULL,
    pair           integer NOT NULL, -- first pair
    duration_pairs integer NOT NULL,
    last_pair      integer   GENERATED ALWAYS AS (pair + duration_pairs - 1) STORED,
    pairs          int4range GENERATED ALWAYS AS (int4range(pair, pair + duration_pairs)) STORED,
    confirmed      boolean NOT NULL DEFAULT false,

    FOREIGN KEY (version_id, term_id) REFERENCES schedule_versions (id, term_id) ON DELETE CASCADE,
    FOREIGN KEY (session_id, term_id, teacher_id, duration_pairs)
        REFERENCES sessions (id, term_id, teacher_id, duration_pairs),
    -- The first and the last pair must exist in the term's grid on that day.
    FOREIGN KEY (term_id, day, pair) REFERENCES time_slots (term_id, day, pair),
    CONSTRAINT assignments_fits_in_day
        FOREIGN KEY (term_id, day, last_pair) REFERENCES time_slots (term_id, day, pair),

    UNIQUE (version_id, session_id, occurrence),
    UNIQUE (id, room_id),
    -- H1: one session per room and slot.
    CONSTRAINT assignments_room_overlap
        EXCLUDE USING gist (version_id WITH =, room_id WITH =, day WITH =, pairs WITH &&),
    -- H2: one session per teacher and slot.
    CONSTRAINT assignments_teacher_overlap
        EXCLUDE USING gist (version_id WITH =, teacher_id WITH =, day WITH =, pairs WITH &&)
);
CREATE INDEX assignments_session_id_idx ON assignments (session_id);
CREATE INDEX assignments_room_id_idx ON assignments (room_id);

--  
-- Dated room use: published lessons and bookings share one table, so one
-- constraint protects both (FR-BOOK-03, FR-SCH-11).
--  

CREATE TABLE room_occupation (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    room_id       bigint    NOT NULL REFERENCES rooms (id),
    during        tstzrange NOT NULL,
    source        text      NOT NULL CHECK (source IN ('lesson', 'booking')),
    status        text      NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cancelled')),
    assignment_id bigint,
    FOREIGN KEY (assignment_id, room_id) REFERENCES assignments (id, room_id),
    CHECK ((source = 'lesson') = (assignment_id IS NOT NULL)),
    -- Finite [start, end) intervals: back-to-back use does not overlap.
    CONSTRAINT room_occupation_during_check CHECK (
        NOT isempty(during)
        -- lower() and upper() are NULL for open ends, and CHECK accepts NULL.
        AND NOT lower_inf(during) AND NOT upper_inf(during)
        AND lower_inc(during) AND NOT upper_inc(during)
        AND isfinite(lower(during)) AND isfinite(upper(during))
    ),
    CONSTRAINT room_occupation_no_overlap
        EXCLUDE USING gist (room_id WITH =, during WITH &&) WHERE (status = 'active')
);
CREATE INDEX room_occupation_assignment_id_idx ON room_occupation (assignment_id);

CREATE TABLE bookings (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occupation_id bigint NOT NULL UNIQUE REFERENCES room_occupation (id),
    user_id       bigint NOT NULL REFERENCES users (id),
    purpose       text   NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX bookings_user_id_idx ON bookings (user_id);

--  
-- Enrollment
--  

-- The primary key allows one stream per course for a student in a term
-- (FR-ENR-04). The foreign key keeps course and term equal to the stream's.
CREATE TABLE enrollments (
    student_id bigint NOT NULL REFERENCES students (id),
    term_id    bigint NOT NULL,
    course_id  bigint NOT NULL,
    stream_id  bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, term_id, course_id),
    FOREIGN KEY (stream_id, term_id, course_id) REFERENCES streams (id, term_id, course_id)
);
CREATE INDEX enrollments_stream_id_idx ON enrollments (stream_id);

-- +goose Down

DROP TABLE enrollments;
DROP TABLE bookings;
DROP TABLE room_occupation;
DROP TABLE assignments;
DROP TABLE schedule_versions;
DROP TABLE generation_runs;
DROP TABLE sessions;
DROP TABLE stream_groups;
DROP TABLE streams;
DROP TABLE curriculum;
DROP TABLE teacher_constraints;
DROP TABLE time_slots;
DROP TABLE term_holidays;
DROP TABLE terms;
DROP TABLE rooms;
DROP TABLE floors;
DROP TABLE buildings;
DROP TABLE courses;
DROP TABLE students;
DROP TABLE groups;
DROP TABLE programs;
DROP TABLE teachers;
DROP TABLE users;
DROP EXTENSION btree_gist;
