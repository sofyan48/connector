#!/bin/bash

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# Cd into the plugin library directory
cd "${SCRIPT_DIR}"/../../src/mod/plugins/connector_plugin/

# Add header to the documentation
echo "# Connector Plugin APIs" >docs.md
echo "This API documentation is auto-generated from the Connector plugin source code." >>docs.md
echo "" >>docs.md
echo "" >>docs.md
echo "<pre><code class='language-go'>" >>docs.md
go doc -all >>docs.md
echo "</code></pre>" >>docs.md

# Replace // import "github.com/sofyan48/connector/mod/plugins/connector_plugin" with
# // import "{{your_module_package_name_in_go.mod}}/mod/plugins/connector_plugin"
sed -i 's|// import "github.com/sofyan48/connector/mod/plugins/connector_plugin"|// import "{{your_module_package_name_in_go.mod}}/mod/plugins/connector_plugin"|g' docs.md

# Use the name Connector in the descriptions, but keep identifiers and header names
perl -pi -e 's/(?<!X-)\bZoraxy\b/Connector/g' docs.md

# Move the generated docs to the plugins/html directory
mv docs.md "../../../../docs/plugins/docs/connector_plugin API.md"

echo "Done generating Connector plugin documentation."
