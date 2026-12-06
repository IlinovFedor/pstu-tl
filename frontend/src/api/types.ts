// Короткие имена типов схемы. Источник — только сгенерированный schema.d.ts (task frontend:gen).
import type { components, operations } from './schema';

export type Schemas = components['schemas'];
export type S<K extends keyof Schemas> = Schemas[K];

export type ErrorCode = S<'ErrorCode'>;
export type UserResponse = S<'UserResponse'>;
export type UserRole = S<'UserRole'>;
export type YearResponse = S<'YearResponse'>;
export type EntityRef = S<'EntityRef'>;
export type RecordResponse = S<'RecordResponse'>;
export type RecordRequest = S<'RecordRequest'>;
export type RecordType = S<'RecordType'>;
export type RecordIssue = S<'RecordIssue'>;
export type Subgroup = RecordRequest['subgroup'];
export type TeacherHours = S<'TeacherHours'>;
export type ClassroomRequirement = S<'ClassroomRequirement'>;
export type ImportCellErrorCode = S<'ImportCellErrorCode'>;
export type PlanHours = S<'PlanHours'>;
export type Term = S<'Term'>;
export type StudyForm = S<'StudyForm'>;
/** Тип группы: студенческий (StudentGroupType) или аспирантский */
export type GroupType = S<'StudentGroupType'> | S<'PostgraduateGroupBase'>['groupType'];
export type GroupResponse = S<'GroupResponse'>;
export type LogSet = S<'LogSet'>;
export type LogSetKind = S<'LogSetKind'>;
export type LogSetSummary = S<'LogSetSummary'>;
export type LogChange = S<'LogChange'>;
export type LogEntityType = S<'LogEntityType'>;
export type Calculations = S<'Calculations'>;

type Json200<O extends keyof operations> = operations[O]['responses'] extends { 200: { content: { 'application/json': infer T } } }
  ? T
  : never;

/** Дисциплина года из GetYearDisciplines */
export type YearDiscipline = Json200<'GetYearDisciplines'>[number];
/** Ответ GetRecordsByYearAndDiscipline */
export type DisciplineRecords = Json200<'GetRecordsByYearAndDiscipline'>;

/** Запись истории любой сущности (`*LogEntry`) — логсет плюс изменение */
export type LogEntry = S<'LogEntryBase'> & LogChange;
