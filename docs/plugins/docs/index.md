<div class="ts-image is-rounded">
    <img src="../assets/banner.png" alt="Connector Plugin Banner" style="width: 100%; height: auto; border-radius: 0.5rem;">
</div>

# Connector Plugins

A plugin adds a feature to Connector without changing Connector itself. These pages explain how to install plugins, and how to write your own.

- **Use plugins:** [install a plugin](1.%20Introduction/3.%20Installing%20Plugin.html) from the App Store, then [assign it to your hosts](1.%20Introduction/4.%20Enable%20Plugins.html).
- **Write a plugin:** read [Getting Started](1.%20Introduction/2.%20Getting%20Started.html), then follow the [Hello World](3.%20Basic%20Examples/1.%20Hello%20World.html) example.
- **Work with Connector from a plugin:** [call its API](2.%20Architecture/7.%20Plugin%20API%20Access.html), or [receive events](2.%20Architecture/8.%20Events.html).

To add domains from your own application, you do not need a plugin. Use the [Domain API](../../api.html) instead. The other guides cover [MCP for AI clients](../../mcp.html), [webhook alerts](../../alerts.html), [security](../../security.html) and [Connector Auth](../../zorxauth.html).

## FAQ
### What skills do I need for developing a plugin?  
Basic HTML, JavaScript, and CSS skills are required, with Go (Golang) being the preferred backend language. However, any programming language that can be compiled into a binary and provide a web server interface will work.  

### Will a plugin crash the whole Connector?  
No. Plugins operate in a separate process from Connector. If a plugin crashes, Connector marks it as stopped and disables it without affecting the core operations. This is by design to ensure stability.  

### Can I sell my plugin?  
Yes, the plugin library and interface design are open source under the LGPL license. You are not required to disclose the source code of your plugin as long as you do not modify the plugin library and use it as-is. For more details on how to comply with the license, refer to the licensing documentation.  

### How can I offer my plugin in the App Store?  
Publish a plugin list of your own, see [Installing Plugin](1.%20Introduction/3.%20Installing%20Plugin.html#create-a-source). To add your plugin to the official list, open a pull request in its [repository](https://github.com/aroz-online/zoraxy-official-plugins).  

## Origin

This documentation is a modified version of the plugin documentation of [Zoraxy](https://github.com/tobychui/zoraxy) by tobychui and its contributors. Connector keeps the plugin API of Zoraxy, so names such as `connector_plugin` and `X-Connector-Requestid` stay the same.

## GNU Free Documentation License

This documentation is licensed under the GNU Free Documentation License, Version 1.3 or any later version published by the Free Software Foundation; with no Invariant Sections, no Front-Cover Texts, and no Back-Cover Texts. You may copy, distribute, and modify this document under the terms of the license.

A copy of the license is available at [https://www.gnu.org/licenses/fdl-1.3.html](https://www.gnu.org/licenses/fdl-1.3.html).