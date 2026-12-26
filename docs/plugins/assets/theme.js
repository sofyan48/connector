/* Things to do before body loads */
// Follows the system until the user selects a theme with the button
function isDarkMode(){
    let saved = localStorage.getItem("darkMode");
    if (saved === null) {
        return window.matchMedia("(prefers-color-scheme: dark)").matches;
    }
    return saved === "enabled";
}

function restoreDarkMode(){
    let dark = isDarkMode();
    // Without one of these classes, Tocas uses the theme of the system
    $("html").toggleClass("is-dark", dark);
    $("html").toggleClass("is-light", !dark);
}
restoreDarkMode();

function updateElementToTheme(isDarkTheme=false){
    if (!isDarkTheme){
        let whiteSrc = $("#sysicon").attr("white_src");
        $("#sysicon").attr("src", whiteSrc);
        $("#darkModeToggle").html(`<span class="ts-icon is-sun-icon"></span>`);

        // Update the rendering text color in the garphs
        if (typeof(changeScaleTextColor) != "undefined"){
            changeScaleTextColor("black");
        }
    
    }else{
        let darkSrc = $("#sysicon").attr("dark_src");
        $("#sysicon").attr("src", darkSrc);
        $("#darkModeToggle").html(`<span class="ts-icon is-moon-icon"></span>`);
        
        // Update the rendering text color in the garphs
        if (typeof(changeScaleTextColor) != "undefined"){
            changeScaleTextColor("white");
        }
    }
}

/* Things to do after body loads */
$(document).ready(function(){
    $("#darkModeToggle").on("click", function() {
        localStorage.setItem("darkMode", isDarkMode() ? "disabled" : "enabled");
        restoreDarkMode();
        updateElementToTheme(isDarkMode());
    });

    updateElementToTheme(isDarkMode());
});