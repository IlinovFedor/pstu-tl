// Короткие имена типов схемы. Источник — только сгенерированный schema.d.ts (task frontend:gen).
import type { components, operations } from './schema';

export type Schemas = components['schemas'];
export type S<K extends keyof Schemas> = Schemas[K];

export type ErrorCode = S<'ErrorCode'>;
export type UserResponse = S<'UserResponse'>;
export type UserRole = S<'UserRole'>;
export type Job = S<'Job'>;
/** Строка состава года: человек в году с должностью и ставкой */
export type YearTeacher = S<'YearTeacherResponse'>;
export type YearResponse = S<'YearResponse'>;
export type RecordResponse = S<'RecordResponse'>;
export type RecordRequest = S<'RecordRequest'>;
export type RecordType = S<'RecordType'>;
export type RecordIssue = S<'RecordIssue'>;
export type Subgroup = S<'Subgroup'>;
export type ClassroomRequirement = S<'ClassroomRequirement'>;
export type ImportCellErrorCode = S<'ImportCellErrorCode'>;
export type PlanHours = S<'PlanHours'>;
export type StudyForm = S<'StudyForm'>;
/** Тип группы: студенческий (StudentGroupType) или аспирантский */
export type GroupType = S<'StudentGroupType'> | S<'PostgraduateGroupBase'>['groupType'];
export type LogSet = S<'LogSet'>;
export type LogSetKind = S<'LogSetKind'>;
export type LogChange = S<'LogChange'>;
export type LogEntityType = S<'LogEntityType'>;

type Json200<O extends keyof operations> = operations[O]['responses'] extends { 200: { content: { 'application/json': infer T } } }
  ? T
  : never;

/** Дисциплина года из GetYearDisciplines */
export type YearDiscipline = Json200<'GetYearDisciplines'>[number];

/** Запись истории любой сущности (`*LogEntry`) — логсет плюс изменение */
export type LogEntry = S<'LogEntryBase'> & LogChange;
