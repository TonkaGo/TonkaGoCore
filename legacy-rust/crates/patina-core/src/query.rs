//! Object query builder (`ARCHITECTURE.md` §7).
//!
//! Templates and services describe object lists with this builder; SQL is
//! built only in `patina-db` from validated parts. There is no raw SQL in
//! templates.

use std::fmt;

use serde_json::{Map, Value};
use thiserror::Error;

/// Default page size for object queries.
pub const DEFAULT_LIMIT: u32 = 50;
/// Hard upper bound for object queries (`ARCHITECTURE.md` §14).
pub const MAX_LIMIT: u32 = 500;

/// Errors raised while building an object query.
#[derive(Debug, Clone, PartialEq, Eq, Error)]
pub enum QueryError {
    #[error("invalid field path: {0}")]
    InvalidField(String),

    #[error("unknown filter operator: {0}")]
    UnknownOperator(String),

    #[error("invalid filter for '{field}': {reason}")]
    InvalidFilter { field: String, reason: String },

    #[error("invalid order: {0}")]
    InvalidOrder(String),

    #[error("invalid path prefix: {0}")]
    InvalidPath(String),
}

/// Comparison operators available in filters.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FilterOp {
    Eq,
    Ne,
    Gt,
    Gte,
    Lt,
    Lte,
    In,
    /// Case-insensitive substring match on the text representation.
    Contains,
    /// Whether the field is present (and not null).
    Exists,
}

impl FilterOp {
    /// Parse an operator from its `$`-prefixed JSON name.
    pub fn parse(raw: &str) -> Result<Self, QueryError> {
        Ok(match raw {
            "$eq" => Self::Eq,
            "$ne" => Self::Ne,
            "$gt" => Self::Gt,
            "$gte" => Self::Gte,
            "$lt" => Self::Lt,
            "$lte" => Self::Lte,
            "$in" => Self::In,
            "$contains" => Self::Contains,
            "$exists" => Self::Exists,
            other => return Err(QueryError::UnknownOperator(other.to_owned())),
        })
    }

    /// The `$`-prefixed JSON name of this operator.
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Eq => "$eq",
            Self::Ne => "$ne",
            Self::Gt => "$gt",
            Self::Gte => "$gte",
            Self::Lt => "$lt",
            Self::Lte => "$lte",
            Self::In => "$in",
            Self::Contains => "$contains",
            Self::Exists => "$exists",
        }
    }
}

/// A scalar value used in filters.
#[derive(Debug, Clone, PartialEq)]
pub enum FilterValue {
    Str(String),
    Number(f64),
    Bool(bool),
    List(Vec<FilterValue>),
    Null,
}

impl FilterValue {
    /// Build a filter value from JSON (scalars and flat arrays only).
    pub fn from_json(value: &Value) -> Result<Self, QueryError> {
        Ok(match value {
            Value::String(text) => Self::Str(text.clone()),
            Value::Number(number) => Self::Number(number.as_f64().unwrap_or(f64::NAN)),
            Value::Bool(flag) => Self::Bool(*flag),
            Value::Null => Self::Null,
            Value::Array(items) => Self::List(
                items
                    .iter()
                    .map(Self::from_json)
                    .collect::<Result<Vec<_>, _>>()?,
            ),
            Value::Object(_) => {
                return Err(QueryError::InvalidFilter {
                    field: String::new(),
                    reason: "nested objects are not supported, use dotted field paths".to_owned(),
                })
            }
        })
    }

    /// Whether this value can be compared with ordering operators.
    pub fn is_scalar(&self) -> bool {
        !matches!(self, Self::List(_))
    }
}

impl fmt::Display for FilterValue {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Str(text) => write!(formatter, "{text:?}"),
            Self::Number(number) => write!(formatter, "{number}"),
            Self::Bool(flag) => write!(formatter, "{flag}"),
            Self::List(items) => {
                let parts: Vec<String> = items.iter().map(ToString::to_string).collect();
                write!(formatter, "[{}]", parts.join(", "))
            }
            Self::Null => write!(formatter, "null"),
        }
    }
}

/// One condition of an object query.
#[derive(Debug, Clone, PartialEq)]
pub struct ObjectFilter {
    /// Dotted field path, e.g. `title` or `title.de`.
    pub field: String,
    pub op: FilterOp,
    pub value: FilterValue,
}

/// Sort direction of an order clause.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SortOrder {
    Asc,
    Desc,
}

/// One order clause of an object query.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OrderClause {
    pub field: String,
    pub direction: SortOrder,
}

/// A complete, validated object query.
#[derive(Debug, Clone, PartialEq)]
pub struct ObjectQuery {
    /// Class name; `None` queries objects of any class.
    pub class_name: Option<String>,
    /// Only objects at or below this path.
    pub path_prefix: Option<String>,
    pub filters: Vec<ObjectFilter>,
    pub order: Vec<OrderClause>,
    pub limit: u32,
    pub offset: u32,
    /// Only published objects (frontend default).
    pub published_only: bool,
    /// Include folder nodes in the result.
    pub include_folders: bool,
}

impl Default for ObjectQuery {
    fn default() -> Self {
        Self {
            class_name: None,
            path_prefix: None,
            filters: Vec::new(),
            order: Vec::new(),
            limit: DEFAULT_LIMIT,
            offset: 0,
            published_only: false,
            include_folders: false,
        }
    }
}

fn is_identifier(raw: &str) -> bool {
    let mut chars = raw.chars();
    match chars.next() {
        Some(c) if c.is_ascii_alphabetic() || c == '_' => {}
        _ => return false,
    }
    chars.all(|c| c.is_ascii_alphanumeric() || c == '_')
}

/// Validate a dotted field path (`title`, `title.de`, `created_at`).
pub fn validate_field_path(raw: &str) -> Result<(), QueryError> {
    if raw.is_empty() || !raw.split('.').all(is_identifier) {
        return Err(QueryError::InvalidField(raw.to_owned()));
    }
    Ok(())
}

fn parse_order_clause(raw: &str) -> Result<OrderClause, QueryError> {
    let trimmed = raw.trim();
    let (direction, field) = match trimmed.as_bytes().first() {
        Some(b'-') => (SortOrder::Desc, &trimmed[1..]),
        Some(b'+') => (SortOrder::Asc, &trimmed[1..]),
        _ => (SortOrder::Asc, trimmed),
    };
    let field = field.trim();
    if field.is_empty() {
        return Err(QueryError::InvalidOrder(raw.to_owned()));
    }
    validate_field_path(field)?;
    Ok(OrderClause {
        field: field.to_owned(),
        direction,
    })
}

/// Parse a filter map such as `{"category": "Technik", "date": {"$gte": "2026-01-01"}}`.
///
/// Plain scalars mean equality, arrays mean `$in`, and objects with `$`-prefixed
/// keys select an operator.
pub fn parse_filters(map: &Map<String, Value>) -> Result<Vec<ObjectFilter>, QueryError> {
    let mut filters = Vec::with_capacity(map.len());
    for (field, value) in map {
        validate_field_path(field)?;
        match value {
            Value::Object(operators) if !operators.is_empty() => {
                if operators.keys().all(|key| key.starts_with('$')) {
                    for (operator, operand) in operators {
                        let op = FilterOp::parse(operator)?;
                        let value = FilterValue::from_json(operand)?;
                        validate_operand(field, op, &value)?;
                        filters.push(ObjectFilter {
                            field: field.clone(),
                            op,
                            value,
                        });
                    }
                } else {
                    return Err(QueryError::InvalidFilter {
                        field: field.clone(),
                        reason: "object values must use $-prefixed operators".to_owned(),
                    });
                }
            }
            Value::Array(_) => {
                let value = FilterValue::from_json(value)?;
                validate_operand(field, FilterOp::In, &value)?;
                filters.push(ObjectFilter {
                    field: field.clone(),
                    op: FilterOp::In,
                    value,
                });
            }
            scalar => {
                let value = FilterValue::from_json(scalar)?;
                validate_operand(field, FilterOp::Eq, &value)?;
                filters.push(ObjectFilter {
                    field: field.clone(),
                    op: FilterOp::Eq,
                    value,
                });
            }
        }
    }
    Ok(filters)
}

fn validate_operand(field: &str, op: FilterOp, value: &FilterValue) -> Result<(), QueryError> {
    let reason = match (op, value) {
        (FilterOp::In, FilterValue::List(_)) => None,
        (FilterOp::In, _) => Some("$in requires an array"),
        (FilterOp::Contains, FilterValue::Str(_)) => None,
        (FilterOp::Contains, _) => Some("$contains requires a string"),
        (FilterOp::Exists, FilterValue::Bool(_)) => None,
        (FilterOp::Exists, _) => Some("$exists requires a boolean"),
        (_, value) if !value.is_scalar() => Some("nested arrays are not supported"),
        (FilterOp::Gt | FilterOp::Gte | FilterOp::Lt | FilterOp::Lte, FilterValue::Null) => {
            Some("ordering comparisons require a string or number")
        }
        (FilterOp::Gt | FilterOp::Gte | FilterOp::Lt | FilterOp::Lte, FilterValue::Bool(_)) => {
            Some("ordering comparisons require a string or number")
        }
        _ => None,
    };
    match reason {
        Some(reason) => Err(QueryError::InvalidFilter {
            field: field.to_owned(),
            reason: reason.to_owned(),
        }),
        None => Ok(()),
    }
}

/// Fluent builder for [`ObjectQuery`].
#[derive(Debug, Clone, Default)]
pub struct ObjectQueryBuilder {
    query: ObjectQuery,
}

impl ObjectQueryBuilder {
    /// Start a query with defaults.
    pub fn new() -> Self {
        Self::default()
    }

    /// Restrict the query to objects of one class.
    pub fn class(mut self, name: impl Into<String>) -> Self {
        self.query.class_name = Some(name.into());
        self
    }

    /// Restrict the query to objects at or below a path.
    pub fn path_prefix(mut self, path: impl Into<String>) -> Self {
        self.query.path_prefix = Some(path.into());
        self
    }

    /// Add a filter condition.
    pub fn filter(mut self, field: &str, op: FilterOp, value: FilterValue) -> Self {
        self.query.filters.push(ObjectFilter {
            field: field.to_owned(),
            op,
            value,
        });
        self
    }

    /// Add an equality filter.
    pub fn filter_eq(self, field: &str, value: impl Into<FilterValue>) -> Self {
        self.filter(field, FilterOp::Eq, value.into())
    }

    /// Replace all filters with the given JSON filter map.
    pub fn filters_from_json(mut self, map: &Map<String, Value>) -> Result<Self, QueryError> {
        self.query.filters = parse_filters(map)?;
        Ok(self)
    }

    /// Append an order clause from a spec like `date` or `-created_at`.
    pub fn order(mut self, spec: &str) -> Result<Self, QueryError> {
        for part in spec.split(',') {
            if part.trim().is_empty() {
                continue;
            }
            self.query.order.push(parse_order_clause(part)?);
        }
        Ok(self)
    }

    /// Append an order clause.
    pub fn order_by(mut self, field: &str, direction: SortOrder) -> Result<Self, QueryError> {
        validate_field_path(field)?;
        self.query.order.push(OrderClause {
            field: field.to_owned(),
            direction,
        });
        Ok(self)
    }

    /// Set the page size (clamped to [`MAX_LIMIT`]).
    pub fn limit(mut self, limit: u32) -> Self {
        self.query.limit = limit.clamp(1, MAX_LIMIT);
        self
    }

    /// Set the number of rows to skip.
    pub fn offset(mut self, offset: u32) -> Self {
        self.query.offset = offset;
        self
    }

    /// Only return published objects.
    pub fn published_only(mut self, flag: bool) -> Self {
        self.query.published_only = flag;
        self
    }

    /// Include folder nodes in the result.
    pub fn include_folders(mut self, flag: bool) -> Self {
        self.query.include_folders = flag;
        self
    }

    /// Finish building.
    pub fn build(self) -> ObjectQuery {
        self.query
    }
}

impl From<&str> for FilterValue {
    fn from(value: &str) -> Self {
        Self::Str(value.to_owned())
    }
}

impl From<String> for FilterValue {
    fn from(value: String) -> Self {
        Self::Str(value)
    }
}

impl From<bool> for FilterValue {
    fn from(value: bool) -> Self {
        Self::Bool(value)
    }
}

impl From<f64> for FilterValue {
    fn from(value: f64) -> Self {
        Self::Number(value)
    }
}

impl From<i64> for FilterValue {
    fn from(value: i64) -> Self {
        Self::Number(value as f64)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn builds_a_query_with_defaults() {
        let query = ObjectQueryBuilder::new().class("NewsArticle").build();
        assert_eq!(query.class_name.as_deref(), Some("NewsArticle"));
        assert_eq!(query.limit, DEFAULT_LIMIT);
        assert_eq!(query.offset, 0);
        assert!(!query.published_only);
        assert!(!query.include_folders);
        assert!(query.filters.is_empty());
    }

    #[test]
    fn clamps_the_limit() {
        let query = ObjectQueryBuilder::new().limit(10_000).build();
        assert_eq!(query.limit, MAX_LIMIT);
        let query = ObjectQueryBuilder::new().limit(0).build();
        assert_eq!(query.limit, 1);
    }

    #[test]
    fn parses_filter_maps() {
        let map = json!({
            "category": "Technik",
            "date": { "$gte": "2026-01-01" },
            "views": { "$lt": 100 },
            "tags": ["a", "b"],
            "featured": true,
            "teaser": { "$contains": "Hallo" },
            "image": { "$exists": true }
        });
        let map = map.as_object().unwrap().clone();
        let filters = parse_filters(&map).expect("valid");
        assert_eq!(filters.len(), 7);
        let op_of = |field: &str| {
            filters
                .iter()
                .find(|filter| filter.field == field)
                .unwrap_or_else(|| panic!("missing filter {field}"))
                .op
        };
        assert_eq!(op_of("category"), FilterOp::Eq);
        assert_eq!(op_of("date"), FilterOp::Gte);
        assert_eq!(op_of("views"), FilterOp::Lt);
        assert_eq!(op_of("tags"), FilterOp::In);
        assert_eq!(op_of("featured"), FilterOp::Eq);
        assert_eq!(op_of("teaser"), FilterOp::Contains);
        assert_eq!(op_of("image"), FilterOp::Exists);
        let featured = filters
            .iter()
            .find(|filter| filter.field == "featured")
            .expect("featured");
        assert_eq!(featured.value, FilterValue::Bool(true));
    }

    #[test]
    fn rejects_unknown_operators_and_bad_fields() {
        let unknown = json!({ "date": { "$between": [1, 2] } });
        let error = parse_filters(unknown.as_object().unwrap()).expect_err("unknown");
        assert_eq!(error, QueryError::UnknownOperator("$between".to_owned()));

        let bad_field = json!({ "my title": "x" });
        let error = parse_filters(bad_field.as_object().unwrap()).expect_err("field");
        assert!(matches!(error, QueryError::InvalidField(_)));

        let nested = json!({ "title": { "de": "x" } });
        let error = parse_filters(nested.as_object().unwrap()).expect_err("nested");
        assert!(matches!(error, QueryError::InvalidFilter { .. }));
    }

    #[test]
    fn validates_operator_operands() {
        let needs_array = json!({ "tags": { "$in": "a" } });
        let error = parse_filters(needs_array.as_object().unwrap()).expect_err("array");
        assert!(matches!(error, QueryError::InvalidFilter { .. }));

        let needs_string = json!({ "title": { "$contains": 5 } });
        let error = parse_filters(needs_string.as_object().unwrap()).expect_err("string");
        assert!(matches!(error, QueryError::InvalidFilter { .. }));

        let needs_bool = json!({ "title": { "$exists": "yes" } });
        let error = parse_filters(needs_bool.as_object().unwrap()).expect_err("bool");
        assert!(matches!(error, QueryError::InvalidFilter { .. }));

        let bad_compare = json!({ "title": { "$gt": true } });
        let error = parse_filters(bad_compare.as_object().unwrap()).expect_err("compare");
        assert!(matches!(error, QueryError::InvalidFilter { .. }));
    }

    #[test]
    fn parses_order_specs() {
        let query = ObjectQueryBuilder::new()
            .order("-date, title")
            .expect("valid")
            .build();
        assert_eq!(
            query.order,
            vec![
                OrderClause {
                    field: "date".to_owned(),
                    direction: SortOrder::Desc,
                },
                OrderClause {
                    field: "title".to_owned(),
                    direction: SortOrder::Asc,
                },
            ]
        );

        let error = ObjectQueryBuilder::new()
            .order("-my title")
            .expect_err("invalid");
        assert!(matches!(error, QueryError::InvalidField(_)));
        let error = ObjectQueryBuilder::new().order("-").expect_err("empty");
        assert!(matches!(error, QueryError::InvalidOrder(_)));
    }

    #[test]
    fn dotted_paths_are_accepted() {
        let map = json!({ "title.de": "Hallo" });
        let filters = parse_filters(map.as_object().unwrap()).expect("valid");
        assert_eq!(filters[0].field, "title.de");
        assert!(validate_field_path("created_at").is_ok());
        assert!(validate_field_path("1abc").is_err());
        assert!(validate_field_path("a..b").is_err());
    }
}
