#!/usr/bin/env bash
# Regenerate the self-hosted Material Symbols subset (wght 200, GRAD 0,
# FILL 0, opsz 24) with the icon ligature names the studio uses. Add a
# new icon name to NAMES, run this script and commit the new woff2.
set -euo pipefail
cd "$(dirname "$0")/.."

NAMES="folder,folder_open,image,description,extension,link,link_off,add_link,home,inventory_2,category,lock,lock_open,search,close,settings,delete,edit,add,upload_file,note_add,create_new_folder,content_copy,content_paste,content_cut,drive_folder_upload,cut,undo,redo,format_bold,format_italic,format_underlined,strikethrough_s,format_align_left,format_align_center,format_align_right,format_align_justify,format_list_numbered,format_list_bulleted,format_indent_increase,format_indent_decrease,format_quote,format_clear,arrow_upward,arrow_downward,publish,save,visibility,visibility_off,refresh,my_location,history,more_vert,drag_indicator,warning,check_circle,error,chevron_right,expand_more,expand_less,translate,grid_view,view_list,rename,drive_file_move,unfold_more,open_in_new,tab,public,mail,subdirectory_arrow_left,subdirectory_arrow_right,home_work,account_tree,check,crop,info,keyboard_arrow_left,keyboard_arrow_right,location_on,north_west,notifications,send,tune,upload,data_object,event,local_shipping,percent,people,payment,confirmation_number,push_pin,delete_sweep,group,language,library_books,science,sell,menu,bug_report,build,checklist,code,notes,schedule,auto_awesome,bolt,fact_check,shopping_cart"

UA="Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"
TEXT=$(python3 -c "import urllib.parse,sys;print(urllib.parse.quote(sys.argv[1]))" "$NAMES")
URL="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined:opsz,wght,FILL,GRAD@24,200,0,0&text=${TEXT}&display=block"

curl -s -A "$UA" "$URL" -o /tmp/tonkago-materials-css.txt
FONTURL=$(grep -o "https://fonts.gstatic.com[^)]*" /tmp/tonkago-materials-css.txt | head -1)
curl -s -A "$UA" "$FONTURL" -o studio/src/studio/ui/material-symbols-subset.woff2
ls -la studio/src/studio/ui/material-symbols-subset.woff2
