#!/bin/bash
# RLHF Feedback Monitoring Script for Open WebUI
# Extracts user ratings and feedback from Open WebUI database
# Usage: ./scripts/monitor_rlhf_feedback.sh [--export-json] [--summary]

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
NAMESPACE="${KUBEAI_NAMESPACE:-kubeai-system}"
POD_NAME="open-webui-0"
DB_PATH="/app/backend/data/webui.db"
EXPORT_FILE="${RLHF_EXPORT_FILE:-rlhf_feedback_$(date +%Y%m%d_%H%M%S).json}"

# Functions
print_header() {
    echo -e "${BLUE}═══════════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}   RLHF Feedback Monitor - Open WebUI${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════════${NC}"
    echo ""
}

check_prerequisites() {
    if ! command -v kubectl &> /dev/null; then
        echo -e "${RED}❌ kubectl not found. Please install kubectl.${NC}"
        exit 1
    fi

    if ! kubectl get pod "$POD_NAME" -n "$NAMESPACE" &> /dev/null; then
        echo -e "${RED}❌ Pod $POD_NAME not found in namespace $NAMESPACE${NC}"
        exit 1
    fi

    echo -e "${GREEN}✅ Prerequisites check passed${NC}\n"
}

get_feedback_count() {
    echo -e "${YELLOW}📊 Feedback Statistics:${NC}"

    # Total messages with ratings
    local total_rated=$(kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" "SELECT COUNT(*) FROM message WHERE rating IS NOT NULL;" 2>/dev/null || echo "0")

    # Positive ratings (rating > 5 or thumbs up)
    local positive=$(kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" "SELECT COUNT(*) FROM message WHERE rating > 5;" 2>/dev/null || echo "0")

    # Negative ratings (rating <= 5 or thumbs down)
    local negative=$(kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" "SELECT COUNT(*) FROM message WHERE rating <= 5 AND rating IS NOT NULL;" 2>/dev/null || echo "0")

    echo -e "  ${GREEN}Total Rated Messages:${NC} $total_rated"
    echo -e "  ${GREEN}Positive Ratings (>5):${NC} $positive"
    echo -e "  ${RED}Negative Ratings (<=5):${NC} $negative"

    if [ "$total_rated" -gt 0 ]; then
        local satisfaction=$(echo "scale=2; $positive * 100 / $total_rated" | bc 2>/dev/null || echo "0")
        echo -e "  ${BLUE}Satisfaction Rate:${NC} ${satisfaction}%"
    fi

    echo ""
}

get_model_ratings() {
    echo -e "${YELLOW}📈 Model Performance:${NC}"

    # Average rating per model (if model info is stored)
    kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" \
        "SELECT
            COALESCE(json_extract(content, '$.model'), 'unknown') as model,
            COUNT(*) as total_messages,
            ROUND(AVG(rating), 2) as avg_rating,
            SUM(CASE WHEN rating > 5 THEN 1 ELSE 0 END) as positive,
            SUM(CASE WHEN rating <= 5 AND rating IS NOT NULL THEN 1 ELSE 0 END) as negative
         FROM message
         WHERE rating IS NOT NULL
         GROUP BY model
         ORDER BY avg_rating DESC;" 2>/dev/null | \
    while IFS='|' read -r model total avg_rating positive negative; do
        if [ -n "$model" ]; then
            echo -e "  ${BLUE}Model:${NC} $model"
            echo -e "    Total: $total | Avg Rating: ${avg_rating}/10 | 👍 $positive | 👎 $negative"
        fi
    done

    echo ""
}

get_recent_feedback() {
    local limit="${1:-10}"

    echo -e "${YELLOW}💬 Recent Feedback (last $limit):${NC}"

    kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" \
        "SELECT
            datetime(created_at, 'unixepoch', 'localtime') as timestamp,
            rating,
            SUBSTR(content, 1, 100) as preview
         FROM message
         WHERE rating IS NOT NULL
         ORDER BY created_at DESC
         LIMIT $limit;" 2>/dev/null | \
    while IFS='|' read -r timestamp rating preview; do
        if [ -n "$timestamp" ]; then
            local emoji="😐"
            [ "$rating" -gt 7 ] && emoji="😊"
            [ "$rating" -lt 4 ] && emoji="😟"

            echo -e "  ${emoji} ${BLUE}$timestamp${NC} | Rating: ${rating}/10"
            echo -e "    Preview: ${preview}..."
            echo ""
        fi
    done
}

export_json() {
    echo -e "${YELLOW}📦 Exporting feedback to JSON...${NC}"

    local json_data=$(kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 -json "$DB_PATH" \
        "SELECT
            id,
            chat_id,
            user_id,
            datetime(created_at, 'unixepoch', 'localtime') as timestamp,
            rating,
            content,
            role
         FROM message
         WHERE rating IS NOT NULL
         ORDER BY created_at DESC;" 2>/dev/null)

    echo "$json_data" > "$EXPORT_FILE"

    echo -e "${GREEN}✅ Exported to: $EXPORT_FILE${NC}"
    echo -e "   File size: $(du -h "$EXPORT_FILE" | cut -f1)"
    echo -e "   Records: $(echo "$json_data" | jq 'length' 2>/dev/null || echo '0')"
    echo ""
}

show_summary() {
    echo -e "${YELLOW}📊 Summary Report:${NC}\n"

    get_feedback_count
    get_model_ratings

    echo -e "${YELLOW}🎯 Insights & Recommendations:${NC}"

    # Check if any model has low ratings
    local low_rated=$(kubectl exec -n "$NAMESPACE" "$POD_NAME" -- \
        sqlite3 "$DB_PATH" \
        "SELECT
            COALESCE(json_extract(content, '$.model'), 'unknown'),
            ROUND(AVG(rating), 2)
         FROM message
         WHERE rating IS NOT NULL
         GROUP BY json_extract(content, '$.model')
         HAVING AVG(rating) < 5;" 2>/dev/null)

    if [ -n "$low_rated" ]; then
        echo -e "  ${RED}⚠️  Low-rated models detected:${NC}"
        echo "$low_rated" | while IFS='|' read -r model avg_rating; do
            [ -n "$model" ] && echo -e "     - $model: ${avg_rating}/10"
        done
        echo -e "  ${YELLOW}💡 Consider tuning or replacing these models${NC}"
    else
        echo -e "  ${GREEN}✅ All models performing well${NC}"
    fi

    echo ""
}

show_usage() {
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Options:"
    echo "  --export-json       Export feedback to JSON file"
    echo "  --summary           Show summary report (default)"
    echo "  --recent N          Show N recent feedback entries (default: 10)"
    echo "  --help              Show this help message"
    echo ""
    echo "Environment Variables:"
    echo "  KUBEAI_NAMESPACE    Kubernetes namespace (default: kubeai-system)"
    echo "  RLHF_EXPORT_FILE    Export file path (default: rlhf_feedback_TIMESTAMP.json)"
    echo ""
    echo "Examples:"
    echo "  $0                           # Show summary"
    echo "  $0 --export-json             # Export to JSON"
    echo "  $0 --recent 20               # Show 20 recent feedback entries"
    echo "  KUBEAI_NAMESPACE=prod $0     # Use different namespace"
    exit 0
}

# Main
main() {
    local mode="summary"
    local recent_limit=10

    # Parse arguments
    while [[ $# -gt 0 ]]; do
        case $1 in
            --export-json)
                mode="export"
                shift
                ;;
            --summary)
                mode="summary"
                shift
                ;;
            --recent)
                mode="recent"
                recent_limit="$2"
                shift 2
                ;;
            --help)
                show_usage
                ;;
            *)
                echo -e "${RED}❌ Unknown option: $1${NC}"
                show_usage
                ;;
        esac
    done

    print_header
    check_prerequisites

    case $mode in
        summary)
            show_summary
            ;;
        export)
            export_json
            ;;
        recent)
            get_recent_feedback "$recent_limit"
            ;;
    esac

    echo -e "${GREEN}✅ Done!${NC}"
}

# Run main if executed (not sourced)
if [ "${BASH_SOURCE[0]}" -ef "$0" ]; then
    main "$@"
fi
